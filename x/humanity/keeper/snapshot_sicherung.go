package keeper

import "maps"

// snapshotSicherung: was Import und Resync vor ihrem Commit im Speicher
// aendern, ausser den Konten und Nullifiern (der Import ergaenzt sie, der
// Resync ersetzt sie als Ganzes; beide nehmen das selbst zurueck) und der
// Finalitaet (nur Resync). Scheitert der Weg, gilt alles wieder wie vorher.
// Bliebe etwas davon stehen, rechnete der Knoten bis zum Neustart eine
// StateRoot, die weder zu seiner Datenbank noch zum Netz passt (OFFEN Nr. 34).
type snapshotSicherung struct {
	pool        *PoolState
	konten      [32]byte // accountSetXOR: saveAccountToDBCtx rechnet die Konten des Snapshots ein
	register    registerSicherung
	umlaufRunde umlaufRundePruefung
	unternehmen map[string]*unternehmenEintrag
	buchSeit    int64
}

// snapshotSicherungLocked: Caller haelt cs.mu.Lock. Die Eintraege der
// Unternehmen sind geteilt: Import und Resync setzen neue ein und aendern
// keinen.
func (cs *ChainState) snapshotSicherungLocked() snapshotSicherung {
	s := snapshotSicherung{pool: cs.pool, konten: cs.accountSetXOR, register: cs.registerSicherungLocked(), umlaufRunde: cs.umlaufRunde}
	w := cs.wirt()
	w.mitSperre(func() { s.unternehmen, s.buchSeit = maps.Clone(w.unternehmen), w.buchSeit })
	return s
}

// snapshotSicherungZurueckLocked: Caller haelt cs.mu.Lock seit der Sicherung.
func (cs *ChainState) snapshotSicherungZurueckLocked(s snapshotSicherung) {
	cs.pool, cs.accountSetXOR, cs.umlaufRunde = s.pool, s.konten, s.umlaufRunde
	cs.registerSicherungZurueckLocked(s.register)
	w := cs.wirt()
	w.mitSperre(func() { w.unternehmen, w.buchSeit = s.unternehmen, s.buchSeit })
}
