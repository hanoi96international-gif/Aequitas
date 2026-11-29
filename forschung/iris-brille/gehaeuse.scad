// Iris-Brille: Gehaeuse fuer 2x Arducam B0332 (OV9281 USB), Waveshare RP2040-Zero, IR-/rote/weisse LEDs.
// Entwurf 1 (nicht gedruckt, nicht anprobiert). Alle Masse in mm.
//
// Koordinaten: x = Breite (0 = Mitte, Nase), z = Hoehe (0 = Augenmitte),
//              y = Tiefe (0 = Anlage an Stirn/Wangenknochen, + = vom Gesicht weg).
// Die Hornhaut liegt ca. HORNHAUT_TIEFE hinter der Anlageebene (y negativ).
//
// Ausgabe:  openscad -D 'teil="koerper"' -o koerper.stl gehaeuse.scad
//           openscad -D 'teil="deckel"'  -o deckel.stl  gehaeuse.scad

teil = "alles";            // "koerper", "deckel", "alles" (Vorschau)

// ---- vor dem Druck an die gelieferten Teile anpassen ----
AUGENABSTAND   = 63;       // Pupillenabstand (Erwachsene ca. 54-74; Kameras sind fest montiert)
ARBEITSABSTAND = 45;       // Hornhaut -> Objektivfront (Iris ca. 260 px mit dem mitgelieferten ~2,8-mm-Objektiv)
HORNHAUT_TIEFE = 12;       // Hornhaut hinter der Anlageebene
LINSEN_HOEHE   = 22;       // Objektivfront ueber Platinenvorderseite (an der gelieferten Kamera messen!)
LOCHBILD       = 34;       // B0332: Platine 38 x 38 mm, Lochbild 34 x 34 (laut Datenblatt)
SCHRAUBE_KERN  = 1.7;      // M2 selbstschneidend in Kunststoff

// ---- Form ----
BREITE = 150; HOEHE = 64; RADIUS = 18; WAND = 2.4;
VERJUENGUNG_B = 12;        // hinten so viel schmaler als am Gesicht
VERJUENGUNG_H = 10;        // hinten so viel flacher
FASE       = 5;            // abgeschraegte Hinterkante
GESICHT_R  = 205;          // Woelbung zum Gesicht: Rand an den Schlaefen ca. 13 mm weiter vorn
FLANSCH    = 7;            // Auflage fuer Schaumstoff-Polster
NASE_B = 38; NASE_H = 28;  // Nasenausschnitt unten Mitte

// ---- abgeleitet ----
OBJEKTIV_Y = ARBEITSABSTAND - HORNHAUT_TIEFE;    // 33
PLATINE_Y  = OBJEKTIV_Y + LINSEN_HOEHE;          // 55: Vorderseite der Kameraplatine
SCHOTT_Y   = PLATINE_Y - 5;                      // Trennwand, Platine auf 3-mm-Distanzen dahinter
TIEFE      = PLATINE_Y + 17;                     // Platz fuer Stecker/Kabel hinter der Platine
DECKEL     = 3;
AUGE_X     = AUGENABSTAND / 2;
$fn = 72;

// Querschnitt in Tiefe y, um 'ein' nach innen versetzt (Aussenform verjuengt sich linear nach hinten)
function t(y) = max(0, min(1, y / TIEFE));
function qb(y, ein) = BREITE - VERJUENGUNG_B * t(y) - 2 * ein;
function qh(y, ein) = HOEHE - VERJUENGUNG_H * t(y) - 2 * ein;
module platte(y, ein) {
    r = max(1, RADIUS - ein);
    for (sx = [-1, 1], sz = [-1, 1])
        translate([sx * (qb(y, ein) / 2 - r), y, sz * (qh(y, ein) / 2 - r)])
            rotate([-90, 0, 0]) cylinder(r = r, h = 0.01);
}
module aussen(y0 = -20) hull() { platte(y0, 0); platte(TIEFE - FASE, 0); platte(TIEFE, FASE * 0.6); }
module innen(ein = WAND, y0 = -30) hull() { platte(y0, ein); platte(TIEFE - FASE, ein); platte(TIEFE, ein + FASE * 0.6); }
module scheibe(y0, y1) translate([-200, y0, -200]) cube([400, y1 - y0, 400]);

module gesicht_schnitt() translate([0, -GESICHT_R, 0]) cylinder(r = GESICHT_R, h = 200, center = true);

module nase() hull() {
    translate([0, -40, -HOEHE / 2 + NASE_H - NASE_B * 0.3]) rotate([-90, 0, 0]) cylinder(d = NASE_B * 0.6, h = 75);
    translate([-NASE_B / 2, -40, -HOEHE / 2 - 1]) cube([NASE_B, 75, 1]);
}

// LED-Halter: Rohr vom Schott nach vorn, Achse zielt auf die Hornhaut; Beinchen gehen durchs Schott.
function rot_auf(v) = [0, acos(v[2] / norm(v)), atan2(v[1], v[0])];
function hornhaut(sx) = [sx * AUGE_X, -HORNHAUT_TIEFE, 0];
function led_orte(sx) = [[sx * AUGE_X - 19, -2], [sx * AUGE_X + 19, -2],     // IR aussen/innen
                         [sx * AUGE_X, 14],                                   // rot 3 mm, Blickpunkt
                         [sx * AUGE_X + sx * 9, 20]];                         // weiss, Pupillenreflex
module led_rohr(xz, ziel, innen_d = 5.2, laenge = 12) {
    p = [xz[0], SCHOTT_Y + 1, xz[1]];
    translate(p) rotate(rot_auf(ziel - p)) difference() {
        cylinder(d = innen_d + 2.4, h = laenge);
        translate([0, 0, 1]) cylinder(d = innen_d, h = laenge);
    }
}
module led_loch(xz) translate([xz[0], SCHOTT_Y - 3, xz[1]]) rotate([-90, 0, 0]) cylinder(d = 3.6, h = 8);

// Schraubdome: in den Ecken des hinteren Querschnitts
function dom(sx, sz) = [sx * (qb(TIEFE, 0) / 2 - 11), sz * (qh(TIEFE, 0) / 2 - 10)];

module koerper() {
    difference() {
        union() {
            difference() {
                intersection() { aussen(); scheibe(-30, TIEFE - DECKEL); }
                innen();
                gesicht_schnitt();
            }
            // Polster-Flansch entlang der gewoelbten Anlage
            intersection() {
                translate([0, -GESICHT_R, 0]) difference() {
                    cylinder(r = GESICHT_R + 3, h = 200, center = true);
                    cylinder(r = GESICHT_R, h = 201, center = true);
                }
                difference() { aussen(); innen(WAND + FLANSCH); }
            }
            intersection() {
                innen(WAND / 2);
                union() {
                    translate([-1, 8, -HOEHE / 2]) cube([2, SCHOTT_Y - 8, HOEHE]);   // Trennwand zwischen den Augen
                    scheibe(SCHOTT_Y, SCHOTT_Y + 2);                                 // Schott
                }
            }
            for (sx = [-1, 1]) {
                for (dx = [-1, 1], dz = [-1, 1])   // Distanzen fuer die Kameraplatine
                    translate([sx * AUGE_X + dx * LOCHBILD / 2, SCHOTT_Y + 2, dz * LOCHBILD / 2])
                        rotate([-90, 0, 0]) difference() {
                            cylinder(d = 5, h = PLATINE_Y - SCHOTT_Y - 2);
                            cylinder(d = SCHRAUBE_KERN, h = 20);
                        }
                o = led_orte(sx);
                led_rohr(o[0], hornhaut(sx));
                led_rohr(o[1], hornhaut(sx));
                led_rohr(o[2], hornhaut(sx), innen_d = 3.2, laenge = 8);
                led_rohr(o[3], hornhaut(sx));
            }
            for (sx = [-1, 1], sz = [-1, 1])     // Schraubdome fuer den Deckel
                translate([dom(sx, sz)[0], SCHOTT_Y, dom(sx, sz)[1]])
                    rotate([-90, 0, 0]) cylinder(d = 7, h = TIEFE - DECKEL - SCHOTT_Y);
        }
        nase();
        for (sx = [-1, 1]) {
            translate([sx * AUGE_X, SCHOTT_Y - 1, 0]) rotate([-90, 0, 0]) cylinder(d = 17, h = 5);   // Objektiv
            for (o = led_orte(sx)) led_loch(o);
        }
        for (sx = [-1, 1], sz = [-1, 1])
            translate([dom(sx, sz)[0], SCHOTT_Y - 1, dom(sx, sz)[1]])
                rotate([-90, 0, 0]) cylinder(d = 2.5, h = TIEFE);   // M3 selbstschneidend
    }
}

module deckel() {
    y0 = TIEFE - DECKEL;
    difference() {
        union() {
            intersection() { aussen(); scheibe(y0, TIEFE + 1); }
            // Zentrierrand (0,2 mm Spiel zur Wand)
            intersection() {
                scheibe(y0 - 3, y0 + 0.5);   // 0,5 mm Ueberlappung mit der Platte
                difference() { innen(WAND + 0.2); innen(WAND + 1.8); }
            }
            // Steuerplatine Waveshare RP2040-Zero (23,5 x 18 mm, ohne Befestigungsloecher):
            // Rahmen zwischen den Kameras, Platine mit doppelseitigem Klebeband, USB-C nach unten
            translate([0, y0 + 0.5, -2]) rotate([90, 0, 0]) linear_extrude(4) difference() {
                square([18.4 + 2.4, 23.9 + 2.4], center = true);
                square([18.4, 23.9], center = true);
                translate([0, -13]) square([10, 4], center = true);   // Durchgang fuer den USB-C-Stecker
            }
        }
        for (sx = [-1, 1], sz = [-1, 1])
            translate([dom(sx, sz)[0], y0 - 5, dom(sx, sz)[1]]) rotate([-90, 0, 0]) {
                cylinder(d = 8, h = 5);                                                    // Platz fuer den Dom
                cylinder(d = 3.3, h = 20);
                translate([0, 0, 5 + DECKEL - 1.8]) cylinder(d1 = 3.3, d2 = 6.4, h = 1.81);   // Senkkopf
            }
        translate([-15, y0 - 5, -HOEHE / 2 - 1]) cube([30, 10, 11]);   // Kabelausgang unten Mitte
        translate([0, TIEFE + 0.01, -qh(TIEFE, 0) / 2 + 11]) rotate([90, 0, 180])   // Schriftzug, 0,6 mm tief
            linear_extrude(0.6) text("aequitas", size = 6.5, halign = "center", valign = "center",
                                     font = "Liberation Sans:style=Bold");
    }
}

if (teil == "koerper") koerper();
else if (teil == "deckel") deckel();
else { color("#2b2b2e") koerper(); color("#3a3a3f") deckel(); }
