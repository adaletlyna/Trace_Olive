"""Trace Olive consumer QR page.

Flask is a supporting service, not a source of truth: it keeps no data, reads the committed ledger through the
read-only gateway, and shows only a whitelisted subset (Handoff sections 8 and 9)."""
import io
import os
import re
import urllib.error
import urllib.request
import json

from flask import Flask, Response, jsonify, render_template, abort

GATEWAY = os.environ.get("TRACE_GATEWAY", "http://127.0.0.1:8081")
PUBLIC_URL = os.environ.get("TRACE_PUBLIC_URL", "http://localhost:5000")
ID_RE = re.compile(r"^[A-Za-z0-9._-]{1,64}$")

# Defence in depth: even if the chaincode view grew, only these fields ever leave this service.
TOP = ("lotId", "oilBatchId", "bottler", "bottlingDate", "bestBefore", "state", "custodian")
QUALITY = ("status", "ruleId", "ruleVersion", "laboratory", "certifiedAt", "zkpVerified")
EVENT = ("custodian", "since", "via")

app = Flask(__name__)


def pick(d, keys):
    return {k: d[k] for k in keys if k in d}


def fetch_lot(lot_id):
    """Returns (http_status, public_dict_or_None)."""
    if not ID_RE.match(lot_id):
        return 400, None
    try:
        with urllib.request.urlopen(f"{GATEWAY}/v1/lots/{lot_id}/public", timeout=15) as r:
            raw = json.loads(r.read())
    except urllib.error.HTTPError as e:
        return (404 if e.code == 404 else 502), None
    except (urllib.error.URLError, TimeoutError, ValueError):
        return 502, None
    view = pick(raw, TOP)
    view["quality"] = pick(raw.get("quality", {}), QUALITY)
    view["custodyHistory"] = [pick(e, EVENT) for e in raw.get("custodyHistory", [])]
    return 200, view


@app.get("/api/lot/<lot_id>")
def api_lot(lot_id):
    code, view = fetch_lot(lot_id)
    if code != 200:
        return jsonify(error={400: "invalid lot id", 404: "lot not found"}.get(code, "ledger unavailable")), code
    return jsonify(view)


@app.get("/lot/<lot_id>")
def page_lot(lot_id):
    code, view = fetch_lot(lot_id)
    if code != 200:
        msg = {400: "This is not a valid lot code.", 404: "No lot with this code is recorded on the ledger."}.get(
            code, "The ledger cannot be reached right now. Please try again later.")
        return render_template("lot.html", view=None, message=msg, lot_id=lot_id), code
    return render_template("lot.html", view=view, message=None, lot_id=lot_id)


@app.get("/qr/<lot_id>.svg")
def qr(lot_id):
    if not ID_RE.match(lot_id):
        abort(400)
    try:
        import segno
    except ImportError:
        abort(501)
    buf = io.BytesIO()
    segno.make(f"{PUBLIC_URL}/lot/{lot_id}", error="m").save(buf, kind="svg", scale=6, border=2)
    return Response(buf.getvalue(), mimetype="image/svg+xml")


@app.get("/")
def index():
    return render_template("lot.html", view=None, message="Scan the QR code on a bottle to see its record.", lot_id="")


@app.after_request
def headers(resp):
    resp.headers["X-Content-Type-Options"] = "nosniff"
    resp.headers["Referrer-Policy"] = "no-referrer"
    resp.headers["Content-Security-Policy"] = "default-src 'self'; style-src 'unsafe-inline'"
    return resp


if __name__ == "__main__":
    app.run(host="127.0.0.1", port=int(os.environ.get("PORT", "5000")))
