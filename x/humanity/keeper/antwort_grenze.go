package keeper

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Antworten anderer Dienste (Seed, Peers, Proof-Server, Triple-Verteiler)
// liest der Knoten nur bis zu einer festen Groesse. Ohne Grenze haelt eine
// einzige Antwort so viel Speicher, wie der Absender schickt, bis die
// Wartezeit des Clients ablaeuft. Eine laengere Antwort ist ein Fehler, sie
// wird nie abgeschnitten gelesen. Die Aufrufer behandeln den Fehler wie eine
// unlesbare Antwort.
const (
	// Status-, Health- und Registrierungsantworten (/api/status,
	// /api/health/combined, /api/peers/register, /health des Proof-Servers).
	antwortGrenzeStatus = 1 << 20
	// Ein einzelner Block (/api/block): dieselbe Grenze wie der Block-Stream.
	antwortGrenzeBlock = maxBlockStreamBytes
	// Liste der Menschen vom Proof-Server (/humans).
	antwortGrenzeMenschen = 16 << 20
	// Antwort des Triple-Verteilers (nur ein Versatz).
	antwortGrenzeTriple = 64 << 10
)

// antwortLesen liest r bis hoechstens grenze Byte. Ist r laenger, liefert es
// einen Fehler und keine Daten.
func antwortLesen(r io.Reader, grenze int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, grenze+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > grenze {
		return nil, fmt.Errorf("Antwort groesser als %d Byte", grenze)
	}
	return body, nil
}

// antwortDekodieren liest r wie antwortLesen und dekodiert den ersten
// JSON-Wert nach v. Wie json.NewDecoder(r).Decode(v): Daten nach dem ersten
// Wert stoeren nicht.
func antwortDekodieren(r io.Reader, grenze int64, v any) error {
	body, err := antwortLesen(r, grenze)
	if err != nil {
		return err
	}
	return json.NewDecoder(bytes.NewReader(body)).Decode(v)
}
