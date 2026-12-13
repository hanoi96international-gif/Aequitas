package keeper

import (
	"time"
)

// Reserve a whole batch's nonce range in one database operation.
//
// THE MEASUREMENT. rpc_phase_stats.go split a transfer into phases under load,
// with the rate limiter out of the way:
//
//	sendRawTransaction   75.63 ms
//	  nonce reservation  19.59 ms   <- 26% of every transfer
//	  TransferAtomic     52.12 ms
//	  everything else     3.92 ms
//
// The nonce batcher's own wait is capped at 1 ms (nonceBatchMaxWait), so those
// 19.6 ms are the Postgres round trip itself — and the per-sender shard lock is
// held across it.
//
// WHY IT IS PURE WASTE HERE. One JSON-RPC batch carries up to 100 transfers
// from a SINGLE sender with CONSECUTIVE nonces; that is what the load
// generator sends and what any batching client naturally sends, since
// consecutive nonces are the only way a sender can have more than one
// transaction in flight. The dispatch loop must apply them in order for
// exactly that reason. So the batch already knows, before it applies anything,
// that it is going to reserve n, n+1, ... n+99 — and it pays a separate
// round trip for each one anyway.
//
// One compare-and-swap from n to n+100 gives the identical result. The check
// is the same check, held under the same shard lock, against the same stored
// value; only the number of round trips changes, from 100 to 1.
//
// WHAT THIS DOES NOT CHANGE. A transfer that fails after its nonce is
// reserved — insufficient balance, say — does not give the nonce back today
// either (sendRawTransaction returns the error and leaves the reservation
// standing, which is also how Ethereum treats a failed transaction). So
// reserving the range up front consumes exactly the nonces the per-item path
// would have consumed.
//
// WHAT IT DOES CHANGE, STATED PLAINLY. If the process dies midway through a
// batch, the database already reads n+100 while only some of those transfers
// were applied. The remaining nonces are skipped, and the sender's next
// transaction at n+50 is answered "nonce too low" until it re-reads its nonce
// with eth_getTransactionCount.
//
// That is the safe direction to fail. The reservation is still fully durable
// BEFORE any transfer is applied, so no transaction can ever be replayed — the
// property the nonce check exists for. A crash costs a client one nonce
// refetch; the opposite trade, reserving lazily, would cost a replay.
//
// CONSERVATIVE BY CONSTRUCTION. Only a run that starts exactly at the stored
// nonce and increases by one each step is reserved as a range. Anything else —
// a gap, a repeat, a decode failure in the middle, a single-item batch, a
// second sender — is left to the per-item path untouched, and answers exactly
// what it answers today.

// nonceVorlaufFrist begrenzt den Vorlauf eines Buendels: Er liest und
// reserviert die Absender nacheinander und beginnt nach dieser Frist keinen
// weiteren (nachVorlaufFrist). Ein Absender, den er noch beginnt, braucht
// hoechstens nonceDBFrist und kontoAnsichtFrist zum Lesen und nonceDBFrist zum
// Reservieren; der ganze Vorlauf dauert also hoechstens etwa 14 s, wie viele
// Absender das Buendel auch traegt (OFFEN Nr. 104). Vorher waren es bis zu
// 5 s je Absender mit mindestens zwei Posten, bei 50 Absendern etwa 250 s.
const nonceVorlaufFrist = kontoAnsichtFrist

// preReserveBatchNonces reserves each sender's consecutive nonce run in one
// database round trip, and marks the items it covered so sendRawTransaction
// skips its own reservation for them. Kann es die Untergrenze eines Absenders
// nicht lesen, markiert es dessen Posten als unbekannt
// (untergrenzeUnbekannt): Sie antworten wiederholbar, ohne erneut zu lesen.
// Nach nonceVorlaufFrist liest und reserviert es fuer keinen weiteren
// Absender (nachVorlaufFrist).
//
// Called from handleRPC's batch path after the parallel decode, so tx and
// sender are already available for every item.
func (s *EVMRPCServer) preReserveBatchNonces(precomputed []*precomputedSendTx, pending []int) {
	if s.state == nil || len(pending) < 2 {
		return
	}
	// Dieselben zwei Sperren, die sendRawTransaction VOR ReserveNonce prueft.
	// Bis zum 23.09.2026 lief diese Vorab-Reservierung an beiden vorbei: der
	// Batch-Weg ruft sie auf, bevor ein Eintrag sendRawTransaction erreicht.
	// Auf einem nur lesenden Knoten (annahme_tor.go) wurden so die Nonces
	// dauerhaft verbraucht, und DANACH lehnte das Tor ab -- die Wallet bekam
	// dort fortan eine Nonce genannt, die der annehmende Knoten als "nonce too
	// high" abweist. Genau das, wovor der Kommentar am Tor warnt. Hier wird
	// nur NICHT reserviert; die Ablehnung selbst (mit ihrem Zaehler und ihrer
	// Meldung) kommt weiterhin aus sendRawTransaction, fuer jeden Eintrag.
	if s.state.nurLesend.Load() || admissionRefusalReason() != "" || s.state.annahmePauseGrund() != nil {
		return
	}

	// Group by sender, keeping batch order. Order is what makes a run
	// contiguous, so it must not be disturbed.
	order := make([]string, 0, 4)
	bySender := make(map[string][]*precomputedSendTx, 4)
	jetzt := nowUnix()
	for _, i := range pending {
		p := precomputed[i]
		if p == nil || p.err != nil || p.tx == nil || p.sender == "" {
			continue
		}
		// Typ 3 und 4 lehnt sendRawTransaction ab (annahme_typ.go): keine
		// Nonce dafuer verbrauchen.
		if !annahmeTypErlaubt(p.tx) {
			continue
		}
		// Dieselbe Chain-ID-Pruefung wie sendRawTransaction VOR seiner
		// Reservierung (chain_id_wechsel.go) -- sonst verbraennten alte
		// 1926-Ueberweisungen eines Opfers nach dem Stichtag dessen Nonces
		// (Sicherheitspruefung #360, Befund 2). Abgelehnt wird weiterhin in
		// sendRawTransaction.
		if p.tx.Protected() {
			_, _, ueb := ueberweisungAusRoh(p.tx)
			if chainIDAnnahmePruefen(p.tx.ChainId(), ueb, jetzt) != nil {
				continue
			}
		}
		// Nur fuer Absender, die dieser Knoten annimmt (Stufe 2: der
		// Zustaendige; sonst der Leiter) -- sonst verbrennt die Reservierung
		// Nonces, die das Tor danach ablehnt.
		if !s.state.nimmtAnFuer(p.sender) {
			continue
		}
		if _, seen := bySender[p.sender]; !seen {
			order = append(order, p.sender)
		}
		bySender[p.sender] = append(bySender[p.sender], p)
	}

	bis := time.Now().Add(nonceVorlaufFrist)
	for _, sender := range order {
		items := bySender[sender]
		if len(items) < 2 {
			// A single transaction gains nothing from a range reservation —
			// it is the same one round trip either way.
			continue
		}
		if time.Now().After(bis) {
			s.nachVorlaufFrist(sender, items)
			continue
		}
		s.reserveOneSenderRun(sender, items)
	}
}

// nachVorlaufFrist: Fuer einen Absender, den der Vorlauf erst nach
// nonceVorlaufFrist erreicht, liest und reserviert er nichts mehr. Kennt die
// Shard den Absender nicht, antworten dessen Posten wiederholbar
// (untergrenzeUnbekannt), wie bei einer unlesbaren Untergrenze: Sonst laese
// jeder Posten sie selbst, nacheinander. Kennt sie ihn, bleiben die Posten
// unmarkiert und gehen den Weg je Posten, der dann nichts liest.
func (s *EVMRPCServer) nachVorlaufFrist(sender string, items []*precomputedSendTx) {
	lock := s.nonceShardFor(sender)
	lock.mu.Lock()
	bekannt := lock.nonces[sender] != 0
	lock.mu.Unlock()
	if bekannt {
		return
	}
	for _, p := range items {
		p.untergrenzeUnbekannt = true
	}
}

// reserveOneSenderRun reserves the longest run of consecutive nonces starting
// at this sender's stored nonce, in one compare-and-swap.
//
// The shard lock is held across the check and the reservation, for the same
// reason the per-item path holds it: releasing between reading the shard's
// nonce and swapping it is the TOCTOU race that once let two goroutines both
// reserve the same nonce (see reserveNoncePerItem's own P0-AUDIT note). Die
// Untergrenze beim ersten Kontakt liest der Lauf vorher, ohne die Sperre
// (untergrenzeVorLesen, OFFEN Nr. 104), und hebt die Shard unter der Sperre
// nur an.
func (s *EVMRPCServer) reserveOneSenderRun(sender string, items []*precomputedSendTx) {
	start := time.Now()

	lock := s.nonceShardFor(sender)
	gelesen, ok := s.untergrenzeVorLesen(lock, sender)
	if !ok {
		// Untergrenze unbekannt: nichts in die Shard und nichts
		// reservieren. Jeder Posten dieses Absenders antwortet an der Stelle
		// seiner Reservierung wiederholbar (untergrenzeUnbekannt), ohne noch
		// einmal zu lesen.
		for _, p := range items {
			p.untergrenzeUnbekannt = true
		}
		return
	}
	lock.mu.Lock()
	defer lock.mu.Unlock()
	uebernimmUntergrenze(lock, sender, gelesen)
	stored := lock.nonces[sender]

	// How far does the run reach? Stop at the first item that is not exactly
	// the next nonce; everything from there on keeps the per-item path, which
	// produces the same "nonce too low"/"nonce too high" answers it does now.
	run := 0
	for _, p := range items {
		if p.tx.Nonce() != stored+uint64(run) {
			break
		}
		run++
	}
	if run < 2 {
		return
	}

	next := stored + uint64(run)
	// Unter der Sperre, hoechstens nonceDBFrist (ReserveNonce).
	reserved, err := s.state.ReserveNonce(sender, stored, next)
	if err != nil || !reserved {
		// Leave every item unmarked. The per-item path then runs exactly as
		// before and reports the real reason, rather than this pre-pass having
		// to reproduce that error handling.
		return
	}
	lock.nonces[sender] = next

	for i := 0; i < run; i++ {
		items[i].nonceReserved = true
	}

	// Counted so the win is visible in the same place the cost was found:
	// rpc_phases' nonce_ms should fall toward zero as coverage rises.
	noteBatchNonceRun(run, time.Since(start))
}
