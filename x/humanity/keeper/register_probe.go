package keeper

// registerSetzenProbe: nur fuer Tests (sonst nil). Sie sieht jedes Register,
// das der Knoten setzt -- den Schluessel in chain_config und die ganze
// Schreibweise --, und prueft, dass er es nach dem naechsten Start wieder lesen
// kann (register_probe_test.go). Die Register der Varianten W und S haben ihre
// eigene Probe (quantenWSetzenProbe).
var registerSetzenProbe func(schluessel, kodiert string)

func registerProbe(schluessel string, kodiert func() string) {
	if registerSetzenProbe != nil {
		registerSetzenProbe(schluessel, kodiert())
	}
}
