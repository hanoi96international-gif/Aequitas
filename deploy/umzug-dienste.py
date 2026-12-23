#!/usr/bin/env python3
"""Umzug C1, NEUER Server: die Dienste neben dem Knoten wieder anlegen.

Knoten und Postgres startet docker compose (deploy/umzug-starten.sh). Die
uebrigen Container (Proof-Server samt Datenbank, Coordinator, Vergleichsdienst,
Caddy) hat auf dem alten Server je ein eigener Workflow angelegt; hier
entstehen sie aus docker inspect des alten Servers (container.json, kam
verschluesselt mit): gleiches Image (umzug/<name>:stand, unter dem Namen, den
es auf dem alten Server hatte; hatte es dort nur einen Digest, bleibt es als
bestand/<name>:umzug), gleiche Umgebung, Volumes, Pfade, Ports, Grenzen und
Neustart-Regel.

Fail-closed: Ist in container.json eine der unten genannten Einstellungen
(FREMD, FREMD_CONFIG und die Pruefungen in argumente) gesetzt, die dieses
Skript nicht nachbaut, bricht es ab, bevor es einen Container anfasst. Eine
Einstellung, die dort nicht steht, faellt nicht auf. Umgebungswerte
stehen nie auf der Befehlszeile und nie im Log, nur die Namen der Variablen,
in denen die alte IP durch die neue ersetzt wurde.

Aufruf: umzug-dienste.py CONTAINER_JSON GESTOPPT ALT_IP NEU_IP
GESTOPPT: Zeilen "name neustart-regel" der vorher laufenden Container.
        umzug-dienste.py --nur-pruefen < docker-inspect-des-alten-servers
Prueft dasselbe, BEVOR der alte Server angehalten wird; startet nichts.
"""
import json
import os
import re
import subprocess
import sys
import tempfile

COMPOSE = {"aequitas-node", "aequitas-postgres"}
NAME = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]{0,80}$")
REF = re.compile(r"^(?!sha256:)[a-z0-9][a-z0-9._/-]{0,200}:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$")
REGELN = {"no", "always", "unless-stopped", "on-failure"}
# HostConfig-Felder, die eine Wirkung haetten, hier aber nicht nachgebaut werden.
FREMD = ("Privileged", "CapAdd", "Devices", "DeviceRequests", "DeviceCgroupRules", "ExtraHosts", "GroupAdd", "Links",
         "VolumesFrom", "Dns", "DnsOptions", "DnsSearch", "Ulimits", "Sysctls", "PidMode", "UTSMode", "UsernsMode",
         "CgroupParent", "CpusetCpus", "CpusetMems", "CpuPeriod", "CpuQuota", "CpuShares", "OomScoreAdj", "OomKillDisable", "MemoryReservation", "KernelMemory",
         "CpuRealtimePeriod", "CpuRealtimeRuntime", "BlkioWeight", "BlkioDeviceReadBps", "BlkioDeviceWriteBps", "BlkioDeviceReadIOps",
         "BlkioDeviceWriteIOps", "StorageOpt", "VolumeDriver", "Isolation", "Annotations", "PublishAllPorts", "AutoRemove")
# Dasselbe unter Config.
FREMD_CONFIG = ("Domainname", "StopTimeout", "Tty", "OpenStdin", "MacAddress")


class Halt(Exception):
    pass


def ip_ersetzen(text, alt, neu):
    return re.sub(r"(?<![0-9.])" + re.escape(alt) + r"(?![0-9])", neu, text)


def argumente(c, regel, image, alt_ip, neu_ip):
    """(docker-run-Argumente ohne Umgebung, Umgebungszeilen, Namen mit neuer IP)"""
    name, cfg, host = c["Name"].lstrip("/"), c["Config"], c["HostConfig"]
    fremd = [k for k in FREMD if host.get(k)] + [k for k in FREMD_CONFIG if cfg.get(k)]
    if host.get("Runtime") not in (None, "", "runc"):
        fremd.append("Runtime")
    if (host.get("RestartPolicy") or {}).get("MaximumRetryCount"):
        fremd.append("Hoechstzahl der Neustarts")
    if (cfg.get("StopSignal") or None) != (image.get("StopSignal") or None):
        fremd.append("StopSignal")
    if host.get("IpcMode") not in (None, "", "private", "shareable"):
        fremd.append("IpcMode")
    netze = list((c.get("NetworkSettings") or {}).get("Networks") or {})
    if len(netze) != 1 or netze[0] in ("host", "none"):
        fremd.append("Netze")
    else:
        netz = c["NetworkSettings"]["Networks"][netze[0]] or {}
        if any((netz.get("IPAMConfig") or {}).values()):
            fremd.append("feste Netzadresse")
    if cfg.get("Hostname") and not c["Id"].startswith(cfg["Hostname"]):
        fremd.append("Hostname")
    if any(o.startswith("seccomp=") and o != "seccomp=unconfined" for o in host.get("SecurityOpt") or []):
        fremd.append("seccomp-Profil")
    if fremd:
        raise Halt(f"{name}: nicht nachgebaute Einstellungen: {', '.join(fremd)}")
    a = ["--name", name, "--restart", regel, "--network", netze[0]]
    for al in netz.get("Aliases") or []:
        if al != name and not c["Id"].startswith(al):
            a += ["--network-alias", al]
    for m in c.get("Mounts") or []:
        quelle = {"volume": m.get("Name"), "bind": m.get("Source")}.get(m.get("Type"))
        if not quelle:
            raise Halt(f"{name}: Einhaengung {m.get('Type')} nicht nachgebaut")
        a += ["-v", f"{quelle}:{m['Destination']}" + ("" if m.get("RW") else ":ro")]
    for ziel, bindungen in sorted((host.get("PortBindings") or {}).items()):
        for b in bindungen or []:
            ip = b.get("HostIp") or ""
            a += ["-p", (f"{ip}:" if ip else "") + f"{b.get('HostPort') or ''}:{ziel}"]
    log = host.get("LogConfig") or {}
    if log.get("Type"):
        a += ["--log-driver", log["Type"]]
    for k, v in sorted((log.get("Config") or {}).items()):
        a += ["--log-opt", f"{k}={v}"]
    for o in host.get("SecurityOpt") or []:
        a += ["--security-opt", o]
    for o in host.get("CapDrop") or []:
        a += ["--cap-drop", o]
    for feld, schalter in (("Memory", "--memory"), ("MemorySwap", "--memory-swap"), ("PidsLimit", "--pids-limit"), ("ShmSize", "--shm-size")):
        if host.get(feld):
            a += [schalter, str(host[feld])]
    if host.get("NanoCpus"):
        # Hoechstens die Kerne dieses Servers: mehr lehnt docker run ab.
        a += ["--cpus", f"{min(host['NanoCpus'] / 1e9, os.cpu_count() or 1):g}"]
    if host.get("ReadonlyRootfs"):
        a.append("--read-only")
    if host.get("Init"):
        a.append("--init")
    for ziel, opt in sorted((host.get("Tmpfs") or {}).items()):
        a += ["--tmpfs", ziel + (f":{opt}" if opt else "")]
    # Was das Image schon vorgibt, bleibt dem Image ueberlassen.
    for feld, schalter in (("User", "--user"), ("WorkingDir", "--workdir")):
        if (cfg.get(feld) or "") != (image.get(feld) or ""):
            a += [schalter, cfg.get(feld) or ""]
    for k, v in sorted((cfg.get("Labels") or {}).items()):
        if (image.get("Labels") or {}).get(k) != v:
            a += ["--label", f"{k}={v}"]
    if (cfg.get("Healthcheck") or None) != (image.get("Healthcheck") or None):
        raise Halt(f"{name}: eigener Healthcheck nicht nachgebaut")
    befehl = []
    if (cfg.get("Entrypoint") or []) != (image.get("Entrypoint") or []):
        if not cfg.get("Entrypoint"):
            raise Halt(f"{name}: leerer Entrypoint nicht nachgebaut")
        a += ["--entrypoint", cfg["Entrypoint"][0]]
        befehl = cfg["Entrypoint"][1:] + (cfg.get("Cmd") or [])
    elif (cfg.get("Cmd") or []) != (image.get("Cmd") or []):
        befehl = cfg.get("Cmd") or []
    umgebung, geaendert = [], []
    for zeile in cfg.get("Env") or []:
        if "\n" in zeile or "\r" in zeile:
            raise Halt(f"{name}: Umgebungswert {zeile.split('=', 1)[0]} mit Zeilenumbruch nicht nachgebaut")
        neu = ip_ersetzen(zeile, alt_ip, neu_ip)
        if neu != zeile:
            geaendert.append(zeile.split("=", 1)[0])
        umgebung.append(neu)
    return a, befehl, umgebung, geaendert


def docker(*a, **kw):
    return subprocess.run(["docker", *a], check=True, text=True, capture_output=True, stdin=subprocess.DEVNULL, **kw).stdout


def planen(alle, regeln, alt_ip, neu_ip):
    """Reihenfolge und Argumente je Dienst; Halt, wenn etwas nicht nachgebaut wird."""
    # Datenbank zuerst, Caddy zuletzt (er macht den Server von aussen sichtbar).
    namen = sorted(set(regeln) - COMPOSE, key=lambda n: (2 if "caddy" in n else 0 if "postgres" in n else 1, n))
    plan = []
    for n in namen:
        if n not in alle:
            raise Halt(f"{n}: fehlt in container.json")
        image = json.loads(docker("image", "inspect", f"umzug/{n}:stand"))[0]["Config"]
        ref = alle[n]["Config"]["Image"]
        if not REF.match(ref):  # nur ein Digest: dafuer gibt es keine Marke
            ref = f"bestand/{n}:umzug"  # umzug/* loescht spaeter das Aufraeumen
        plan.append((n, ref, *argumente(alle[n], regeln[n], image, alt_ip, neu_ip)))
    return plan


def pruefen():
    alle = {c["Name"].lstrip("/"): c for c in json.load(sys.stdin)}
    if not COMPOSE <= set(alle):
        raise Halt("Knoten oder Datenbank fehlt unter den laufenden Containern")
    regeln = {}
    for n, c in alle.items():
        regeln[n] = c["HostConfig"]["RestartPolicy"]["Name"] or "no"
        if not NAME.match(n) or regeln[n] not in REGELN:
            raise Halt("Container mit ungueltigem Namen oder ungueltiger Neustart-Regel")
    # Die Adressen stehen hier noch nicht fest; ersetzt wird nichts.
    print("nachbaubar: " + " ".join(p[0] for p in planen(alle, regeln, "0.0.0.0", "0.0.0.0")))


def main():
    if sys.argv[1:] == ["--nur-pruefen"]:
        return pruefen()
    pfad, gestoppt, alt_ip, neu_ip = sys.argv[1:5]
    with open(pfad, encoding="utf-8") as f:
        alle = {c["Name"].lstrip("/"): c for c in json.load(f)}
    regeln = {}
    with open(gestoppt, encoding="utf-8") as f:
        for z in f.read().splitlines():
            t = z.split()
            if len(t) != 2 or not NAME.match(t[0]) or t[1] not in REGELN:
                raise Halt("Liste der vorher laufenden Container hat eine ungueltige Zeile")
            regeln[t[0]] = t[1]
    plan = planen(alle, regeln, alt_ip, neu_ip)
    da = set(docker("ps", "-a", "--format", "{{.Names}}").split())
    for n, ref, a, befehl, umgebung, geaendert in plan:
        docker("tag", f"umzug/{n}:stand", ref)
        if n in da:  # zweiter Versuch: sauber anhalten, dann neu
            docker("stop", "-t", "60", n)
            docker("rm", n)
        with tempfile.NamedTemporaryFile("w", dir="/root/.umzug" if os.path.isdir("/root/.umzug") else None, encoding="utf-8") as f:
            f.write("\n".join(umgebung) + "\n")
            f.flush()
            docker("run", "-d", "--pull", "never", *a, "--env-file", f.name, ref, *befehl)
        print(f"  gestartet: {n}" + (f" (neue IP in: {', '.join(geaendert)})" if geaendert else ""), flush=True)


if __name__ == "__main__":
    try:
        main()
    except Halt as e:
        sys.exit(f"ABBRUCH: {e}")
    except subprocess.CalledProcessError as e:
        # Ohne die Argumente: nur Unterbefehl und Dockers eigene Meldung.
        sys.exit(f"ABBRUCH: docker {e.cmd[1]} scheiterte: {(e.stderr or '').strip()[:300]}")
