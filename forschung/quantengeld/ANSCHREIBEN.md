# Anschreiben an Forschende (Vorlage)

Verschickt **nur der Betreiber**, von der eigenen Adresse. Vor dem Senden:
- `<Name>` und `<Arbeit>` ausfüllen,
- die genannte Arbeit selbst gelesen haben,
- nichts versprechen, was nicht beschlossen ist (Geld, Stellen, Zeitpläne).

Forschende antworten eher auf eine kurze, konkrete Frage als auf eine Vision.

---

**Betreff:** Question on quantum lightning for a proof-of-personhood ledger

Dear Prof. `<Name>`,

I run Aequitas, an open-source blockchain where each verified person receives
the same one-time allocation (1,000 AEQ). Uniqueness of persons comes from
biometric deduplication, not from physics. We are making the classical side
post-quantum (ML-DSA, ML-KEM).

We are studying whether the ledger could later act as the issuer for quantum
banknotes, following `<Arbeit>` (e.g. Coladangelo & Sattath, Quantum 2020).
Small exact simulations, a protocol model of lock → offline transfer →
bolt-to-signature → redeem, and the open questions are public:
https://github.com/hanoi96international-gif/Aequitas/tree/main/forschung/quantengeld

One result from our simulations: for a group-action note verified by a single
projection on an m-qubit Fourier state, an honest note survives storage with
exactly (1 − p)^m under independent depolarizing noise (p = per-qubit flip
probability, any serial number; checked against all 4^m Pauli errors). Without
error correction, a note held for one day would need coherence times of
decades, while Wiesner-style private verification needs only 2.5–10× the
storage time (rauschen.py, rauschen_oeffentlich.py).

Our concrete question: which quantum-lightning candidate would you consider
the most credible basis today, and is anyone working on noise-tolerant
public verification beyond the oracle model (e.g. arXiv:2407.06463)?

We are not asking for a commitment. A short pointer would already help a lot.

Best regards,
`<Name des Betreibers>`

---

**Deutsche Fassung** (für deutschsprachige Gruppen) sinngemäß gleich. Kurz
halten und die eine konkrete Frage an den Schluss stellen.

---

## Vorlage 2: an den BMFTR-Verbund „Quanten-Token“ (deutsch)

Stand 16.11.2026. Hintergrund in `ANALYSE.md`, Abschnitt 6. Adressaten sind
die Autorinnen und Autoren von *Practical quantum tokens: challenges and
perspectives* (arXiv 2602.10621), z. B. die Koordination eines der Projekte
QuaMToMe, HybridQToken, Q.TOK, QPIS, DIQTOK, NEQSIS oder Q-ToRX. Für die
Kryptografie: der Abschnitt „Quantum tokens in the post-quantum world“.

Vor dem Senden: den Artikel selbst gelesen haben, `<Name>` ausfüllen, nichts
zusagen, was nicht beschlossen ist.

---

**Betreff:** Quanten-Token auf einer laufenden Kette – Anwendungsfall für Ihre Speicher?

Sehr geehrte/r `<Name>`,

ich betreibe Aequitas, eine quelloffene Blockchain mit „ein Mensch, ein
Konto“. Die klassische Seite ist post-quantensicher (ML-DSA-65). Ein
Register für Quanten-Noten läuft schon im Hauptnetz: Seriennummern, Deckung
in der Währung, Freischaltung durch eine Mehrheit unabhängiger Prüfer,
Einlösen. Es ist schlafend, bis es ein tragfähiges Verfahren gibt.

In Ihrem Artikel schreiben Sie, dass eine durchgehende Token-Infrastruktur von
der Ausgabe bis zur Prüfung noch nicht gezeigt ist. Genau diesen Teil könnten
wir beitragen. Wir haben dafür ein Modell gebaut, Wiesner-Noten mit klassischer
Prüfung, bei dem das Prüfgeheimnis nicht bei einer Bank liegt, sondern in
Anteilen bei den Validatoren der Kette:
https://github.com/hanoi96international-gif/Aequitas/blob/main/forschung/quantengeld/ANALYSE.md
(Simulation mit Angriffen: `wiesner_verteilt.py`).

Unsere Frage: Wäre ein gemeinsamer Versuch denkbar, bei dem ein Token aus
einem Ihrer Speicher über die Kette ausgegeben, klassisch geprüft und
eingelöst wird? Wir stellen Software und Kette, Sie den Speicher.

Wir bitten um keine Zusage. Schon ein Hinweis, welches Projekt am besten
passt, hilft uns sehr.

Mit freundlichen Grüßen
`<Name des Betreibers>`

---

## Vorlage 3: Kleinförderung der Unitary Foundation (englisch, Entwurf)

Stand 16.11.2026. Laut Suchergebnis 4.000 $, laufend (vor dem Antrag auf
der offiziellen Seite prüfen: Formular, Bedingungen, Lizenz). Nur Arbeiten
nennen, die es gibt; kein Ergebnis versprechen.

> **Project:** Open-source simulation and ledger specification for decentralized,
> classically verified quantum tokens.
>
> **What exists:** an open-source ledger (Go) with a live, dormant register for quantum
> notes (issuance, backing, threshold activation, redemption), and exact simulations of
> Wiesner-type notes, group-action notes and their noise requirements
> (`forschung/quantengeld/`).
>
> **What the grant funds (6 months):**
> 1. Noise-tolerant parameters for classically verified private notes, following
>    Kumar 2019, inside `wiesner_verteilt.py`.
> 2. Blind verification requests, so validators do not learn which note is checked.
> 3. A runnable ledger specification (like `bruecke_kette.py`) and a short write-up for
>    IACR ePrint.
> 4. A small hardware experiment on a trapped-ion device (minting and classical
>    verification of a few-qubit note).
>
> **Open source:** everything stays public in the repository.

## Vorlage 4: an die Autoren der S-Token (Cambridge, Bristol; englisch)

An: Adrian Kent, Damián Pitalúa-García (Cambridge, DAMTP), John Rarity (Bristol). Die
Adressen stehen in der Arbeit (arXiv:2104.11717). Verschickt wird nur vom Betreiber.
**Anhang:** das Preprint als PDF (aus `EPRINT_ENTWURF.md`, Stand 02.12.2026; Erzeugen: pandoc mit
`-f markdown+lists_without_preceding_blankline` nach HTML, dann im Browser als PDF drucken).

> **Subject:** Your memoryless quantum tokens on a public ledger – preprint and a request
> for a joint first token over a real link
>
> Dear Professor Kent, Dr Pitalúa-García, Professor Rarity,
>
> we build Aequitas, an open-source ledger with a universal basic income. Your paper
> “Practical quantum tokens without quantum memories and experimental tests” (npj QI 8, 28,
> 2022) is the basis of what we consider the most realistic route to quantum tokens today.
> We replaced the bank by the ledger's validators and implemented the ledger side; the
> attached preprint describes it (§4.5 for issuance over a channel).
>
> - **Senders and sections.** v senders each prepare one section of the pulses from their
>   own randomness and commit them under one Merkle root, so no single party knows the
>   token (threshold t of v).
> - **Your reporting and sampling steps on the ledger.** The holder reports her detected
>   pulses exactly once; every section must reach γ_det, which closes a skewed report in
>   league with one sender. The positions are then drawn from a public beacon (drand)
>   equally per section. Acceptance points check offline against disjoint samples.
> - **Parameters from your bound.** We use λ(θ, β) of your Lemmas 2–3 and Theorem 1 (our
>   tool reproduces your Fig. 5), count multi-photon pulses as known to the forger, and
>   bond aborts after reporting, which bounds repeated tries at 2^-39.6 each.
>
> Everything is implemented, tested and dormant; no real channel has been used. We would
> value your view on two questions: (1) is equal-per-section reporting and sampling
> enough against a holder in league with t − 1 senders, and (2) is a per-try bound with an
> abort bond the right model for adaptive retries? And we would be glad to know whether a
> first token over your sender and receiver would be of interest: our analysis says an
> attenuated laser with μ ≤ 0.05 and Si-SPADs would suffice on paper, but only a
> measurement can tell.
>
> Kind regards,
> [Name], Aequitas
> [E-Mail]

## Vorlage 5: Abschlussarbeit oder Praktikum an einer Uni (deutsch)

An: Arbeitsgruppen für Quantenoptik mit einem Aufbau für Einzelphotonen (BB84-Sender mit
abgeschwächtem Laser oder Verschränkungsquelle, Si-SPADs). Adressen sucht der Betreiber
selbst; verschickt wird nur von ihm, erst nach dem Preprint (F1). Plan dazu:
`UEBERGANG.md`, Abschnitt 10. **Nicht** an Gruppen mit Lehr-Kits aus hellem Laserlicht.

> **Betreff:** Thema für eine Abschlussarbeit: der erste physikalisch geschützte
> Quanten-Token auf einer öffentlichen Kette
>
> Sehr geehrte/r [Anrede] [Name],
>
> wir entwickeln Aequitas, eine quelloffene Kette mit Grundeinkommen. Auf ihr laufen seit
> November 2026 Quanten-Token nach Kent u. a. (npj Quantum Information 8, 28, 2022). Heute
> entstehen sie in Cloud-Aufträgen; damit schützt ein Geheimnis, nicht die Physik.
> Physikalisch unfälschbar wird ein Token erst, wenn die Inhaberin selbst Einzelphotonen
> misst. Die Regeln der Kette dafür sind gebaut und schlafen; es fehlen die Werkzeuge für
> die Annahme über eine Leitung und eine gemessene Leitung.
>
> Wir bieten dafür ein Thema für eine Bachelor- oder Masterarbeit oder ein Praktikum an:
> - **Aufgabe:** an einem vorhandenen Aufbau Fehlerrate, Verkippung der Basen,
>   Mehrphotonen-Anteil und Nachweiswahrscheinlichkeit messen und darüber einen ersten
>   Token ausgeben.
> - **Von uns:** die gesamte Software (Spezifikation, Werkzeuge, App, Prüfung auf der
>   Kette, alles quelloffen), ein Messprotokoll und Hilfe bei der Auswertung.
> - **Hardware:** nach unserer Rechnung sollte ein vorhandener Aufbau mit abgeschwächtem
>   Laser (μ ≤ 0,05) und Si-SPADs reichen; das prüft die Messung.
> - **Ergebnis:** nach unserem Wissen der erste Token auf einer öffentlichen Kette, den die
>   Physik vor dem Verdoppeln schützt. Veröffentlicht wird nur mit Ihrer Zustimmung.
>
> Das Preprint liegt bei: [Link zu IACR ePrint]. Die Rechnungen und Selbsttests stehen
> unter https://github.com/hanoi96international-gif/Aequitas/tree/main/forschung/quantengeld
>
> Mit freundlichen Grüßen
> [Name], Aequitas
> [E-Mail]
