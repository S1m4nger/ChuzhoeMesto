#!/usr/bin/env python3
"""Exercise private draft editing and photo storage against a disposable live API.

Uses only Python's standard library and synthetic PNG bytes. The two accounts,
case records and accepted photos remain in the selected test installation.
"""

import binascii
import hashlib
import http.cookiejar
import io
import json
import os
import struct
import uuid
import zlib
from zipfile import ZipFile
from datetime import datetime, timezone
from urllib.error import HTTPError
from urllib.request import HTTPCookieProcessor, Request, build_opener

API_URL = os.environ.get("API_URL", "http://127.0.0.1:8080").rstrip("/")
WEB_ORIGIN = os.environ.get("WEB_ORIGIN", "http://localhost:5173")
CHECKS = 0


def check(condition, message):
    global CHECKS
    if not condition:
        raise AssertionError(message)
    CHECKS += 1


def synthetic_png(width=2, height=2):
    def chunk(kind, data):
        return (struct.pack(">I", len(data)) + kind + data
                + struct.pack(">I", binascii.crc32(kind + data) & 0xffffffff))
    # Deliberately include private-looking metadata; re-encoding must remove it.
    return (b"\x89PNG\r\n\x1a\n"
            + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0))
            + chunk(b"tEXt", b"Comment\x00synthetic-private-metadata")
            + chunk(b"IDAT", zlib.compress(b"\x00\xff\x00\x00\x00\xff\x00" * 2))
            + chunk(b"IEND", b""))


def multipart(kind, data, revision, mime="image/png", extra_fields=None):
    boundary = "chuzhoe-" + uuid.uuid4().hex
    fields = {"evidence_type": kind, "revision": str(revision), **(extra_fields or {})}
    parts = []
    for name, value in fields.items():
        parts.append((f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"'
                      f'\r\n\r\n{value}\r\n').encode())
    parts.append((f'--{boundary}\r\nContent-Disposition: form-data; name="file"; '
                  f'filename="synthetic.png"\r\nContent-Type: {mime}\r\n\r\n').encode()
                 + data + f"\r\n--{boundary}--\r\n".encode())
    return b"".join(parts), f"multipart/form-data; boundary={boundary}"


class Client:
    def __init__(self):
        self.jar = http.cookiejar.CookieJar()
        self.opener = build_opener(HTTPCookieProcessor(self.jar))

    def request(self, method, path, body=None, *, content_type=None, origin=WEB_ORIGIN):
        headers = {"Accept": "application/json, image/jpeg"}
        if origin is not None:
            headers["Origin"] = origin
        if isinstance(body, dict):
            body = json.dumps(body).encode()
            content_type = "application/json"
        if content_type:
            headers["Content-Type"] = content_type
        req = Request(API_URL + path, data=body, headers=headers, method=method)
        try:
            response = self.opener.open(req, timeout=30)
        except HTTPError as exc:
            response = exc
        with response:
            raw = response.read()
            status, result_headers = response.status, response.headers
        check("no-store" in result_headers.get("Cache-Control", ""),
              f"{method} {path}: private response must be no-store")
        payload = json.loads(raw) if raw and "application/json" in result_headers.get("Content-Type", "") else raw
        return status, payload, result_headers

    def expect(self, method, path, expected, body=None, **kwargs):
        status, payload, headers = self.request(method, path, body, **kwargs)
        accepted = (expected,) if isinstance(expected, int) else expected
        check(status in accepted, f"{method} {path}: expected {accepted}, got {status}")
        if status >= 400:
            check(isinstance(payload, dict) and isinstance(payload.get("error"), dict),
                  f"{path}: structured error required")
            check(bool(payload["error"].get("request_id")), f"{path}: request ID required")
        return payload, headers

    def upload(self, case_id, kind, data, revision, expected=201, **kwargs):
        body, content_type = multipart(kind, data, revision, kwargs.pop("mime", "image/png"),
                                       kwargs.pop("extra_fields", None))
        return self.expect("POST", f"/api/v1/cases/{case_id}/evidence", expected, body,
                           content_type=content_type, **kwargs)[0]


def main():
    alice, bob, anonymous = Client(), Client(), Client()
    suffix = uuid.uuid4().hex
    for client, label in ((alice, "a"), (bob, "b")):
        client.expect("POST", "/api/v1/auth/register", 201,
                      {"email": f"photos-{label}-{suffix}@example.invalid",
                       "password": "Synthetic-private-photos-password!",
                       "display_name": f"Synthetic Photos {label.upper()}"})
    original = {"plate_raw": "А000АА00", "address_raw": "Тестовый город, Примерная улица, 1",
                "narrative": "Синтетическое сообщение о предполагаемом нарушении.",
                "captured_at": datetime.now(timezone.utc).isoformat()}
    created, _ = alice.expect("POST", "/api/v1/cases", 201, original)
    case = created["case"]
    case_id = case["id"]
    path = f"/api/v1/cases/{case_id}"
    check(case["revision"] == 1, "new draft revision must start at one")
    edit = {**original, "plate_raw": "А001АА00", "latitude": 56.0,
            "longitude": 60.0, "revision": case["revision"]}
    anonymous.expect("PATCH", path, 401, edit)
    alice.expect("PATCH", path, 403, edit, origin=None)
    denied, _ = bob.expect("PATCH", path, 404, edit)
    missing, _ = bob.expect("PATCH", f"/api/v1/cases/{uuid.uuid4()}", 404, edit)
    check((denied["error"]["code"], denied["error"]["message"])
          == (missing["error"]["code"], missing["error"]["message"]),
          "foreign edit must not reveal record existence")
    alice.expect("PATCH", path, 400, {**edit, "longitude": None})
    alice.expect("PATCH", path, 400, {**edit, "latitude": 91.0})
    updated, _ = alice.expect("PATCH", path, 200, edit)
    case = updated["case"]
    check(case["revision"] > edit["revision"], "edit must increment revision")
    check(case["plate_raw"] == "А001АА00", "manual plate correction must persist")
    check(case["latitude"] == 56.0 and case["longitude"] == 60.0,
          "consented coordinates must persist in own detail")
    alice.expect("PATCH", path, 409, edit)
    edit = {**edit, "revision": case["revision"], "latitude": None, "longitude": None}
    updated, _ = alice.expect("PATCH", path, 200, edit)
    case = updated["case"]
    check(case.get("latitude") is None and case.get("longitude") is None,
          "reporter must be able to remove coordinates")

    image = synthetic_png()
    anonymous.upload(case_id, "wide", image, case["revision"], expected=401)
    bob.upload(case_id, "wide", image, case["revision"], expected=404)
    alice.upload(case_id, "wide", image, case["revision"], expected=403, origin=None)
    alice.upload(case_id, "wide", b"<svg xmlns='http://www.w3.org/2000/svg'/>",
                 case["revision"], expected=(400, 415))
    alice.upload(case_id, "wide", image + b"x" * (8 * 1024 * 1024),
                 case["revision"], expected=(400, 413))
    alice.upload(case_id, "wide", synthetic_png(8192, 8192),
                 case["revision"], expected=(400, 413, 415))
    alice.upload(case_id, "wide", image, case["revision"], expected=400,
                 extra_fields={"private_object_key": "forged/client/key"})
    incomplete, _ = alice.expect("GET", f"{path}/submission-preview", 200)
    check(len(incomplete["missing"]) == 2, "preview must identify both missing photo categories")
    alice.expect("POST", f"{path}/finalize", 409, {"revision": case["revision"], "confirmed": True})
    before_upload = case["revision"]
    case = alice.upload(case_id, "wide", image, before_upload)["case"]
    check(case["revision"] > before_upload, "upload must increment revision")
    alice.upload(case_id, "wide", image, case["revision"], expected=409)
    alice.upload(case_id, "plate", image, before_upload, expected=409)
    case = alice.upload(case_id, "plate", image, case["revision"])["case"]
    check({entry["evidence_type"] for entry in case["evidence"]} == {"wide", "plate"},
          "both photo categories must be persisted")
    check(len(case["evidence"]) == 2, "only two evidence records expected")
    for entry in case["evidence"]:
        check("private_object_key" not in entry and "preview_object_key" not in entry,
              "API must not expose storage keys")
        check(bool(entry["expires_at"]), "evidence must have bounded retention metadata")
        check(entry["preview_url"].startswith(f"{path}/evidence/"),
              "preview URL must use authenticated same-origin API")
        raw, headers = alice.expect("GET", entry["preview_url"], 200)
        check(headers.get("Content-Type", "").startswith("image/jpeg"), "preview must be re-encoded JPEG")
        check(isinstance(raw, bytes) and raw.startswith(b"\xff\xd8") and raw.endswith(b"\xff\xd9"),
              "preview must contain a complete JPEG")
        check(b"Exif\x00\x00" not in raw and b"synthetic-private-metadata" not in raw,
              "preview must strip original metadata")
        anonymous.expect("GET", entry["preview_url"], 401)
        bob.expect("GET", entry["preview_url"], 404)
    wide = next(entry for entry in case["evidence"] if entry["evidence_type"] == "wide")
    delete_path = f"{path}/evidence/{wide['id']}"
    bob.expect("DELETE", delete_path, 404, {"revision": case["revision"]})
    alice.expect("DELETE", delete_path, 403, {"revision": case["revision"]}, origin=None)
    alice.expect("DELETE", delete_path, 409, {"revision": before_upload})
    result, _ = alice.expect("DELETE", delete_path, 200, {"revision": case["revision"]})
    case = result["case"]
    check(len(case["evidence"]) == 1, "deleted photo must disappear from metadata")
    alice.expect("GET", wide["preview_url"], 404)
    case = alice.upload(case_id, "wide", image, case["revision"])["case"]
    reloaded, _ = alice.expect("GET", path, 200)
    check(len(reloaded["case"]["evidence"]) == 2, "both photos must survive detail reload")
    review, _ = alice.expect("GET", f"{path}/submission-preview", 200)
    check("А001АА00" in review["text"] and not review["missing"] and review["revision"] == case["revision"], "preview must match current facts")
    bob.expect("GET", f"{path}/submission-preview", 404)
    anonymous.expect("GET", f"{path}/submission-preview", 401)
    alice.expect("GET", f"{path}/package", 409)
    confirmation = {"revision": case["revision"], "confirmed": True}
    bob.expect("POST", f"{path}/finalize", 404, confirmation)
    alice.expect("POST", f"{path}/finalize", 403, confirmation, origin=None)
    alice.expect("POST", f"{path}/finalize", (400, 409), {**confirmation, "confirmed": False})
    alice.expect("POST", f"{path}/finalize", 409, {**confirmation, "revision": before_upload})
    ready, _ = alice.expect("POST", f"{path}/finalize", 200, confirmation)
    case = ready["case"]
    check(case["status"] == "ready" and case["revision"] > confirmation["revision"], "confirmation must finalize the case")
    alice.expect("PATCH", path, 409, {**edit, "revision": case["revision"]})
    bob.expect("GET", f"{path}/package", 404)
    anonymous.expect("GET", f"{path}/package", 401)
    raw, headers = alice.expect("GET", f"{path}/package", 200)
    check(headers.get("Content-Type") == "application/zip" and "attachment" in headers.get("Content-Disposition", ""),
          "package must download as ZIP")
    with ZipFile(io.BytesIO(raw)) as archive:
        check(set(archive.namelist()) == {"complaint.txt", "complaint.html", "evidence.json", "photos/wide.png", "photos/plate.png"},
              "package must contain only the expected entries")
        check("А001АА00" in archive.read("complaint.txt").decode(), "export must contain the reviewed plate")
        check(all(archive.read(f"photos/{kind}.png") == image for kind in ("wide", "plate")), "export must preserve original bytes")
        index = json.loads(archive.read("evidence.json"))
        check({entry["kind"] for entry in index["photos"]} == {"wide", "plate"}, "index must identify both photos")
        check(all(entry["sha256"] == hashlib.sha256(archive.read(entry["filename"])).hexdigest()
                  for entry in index["photos"]), "index hashes must match the packaged originals")
    status_path = f"{path}/submission-status"
    alice.expect("POST", status_path, 409, {"revision": case["revision"], "status": "external_response_recorded"})
    status = {"revision": case["revision"], "status": "submitted_by_user"}
    bob.expect("POST", status_path, 404, status)
    submitted, _ = alice.expect("POST", status_path, 200, status)
    check(submitted["case"]["status"] == "submitted_by_user", "submission status must be user-reported")
    result, _ = alice.expect("POST", status_path, 200, {"revision": submitted["case"]["revision"], "status": "external_response_recorded"})
    check(result["case"]["status"] == "external_response_recorded", "external response must be recordable")
    preview_url = case["evidence"][0]["preview_url"]
    alice.expect("POST", "/api/v1/auth/logout", 204)
    alice.expect("GET", preview_url, 401)
    bob.expect("POST", "/api/v1/auth/logout", 204)
    print(f"PASS: {CHECKS} evidence assertions; draft revisions, coordinates, private uploads, "
          "image limits, owner isolation, finalization, ZIP and external status")


if __name__ == "__main__":
    main()
