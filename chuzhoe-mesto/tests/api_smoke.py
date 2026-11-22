#!/usr/bin/env python3
"""Live API acceptance checks using synthetic accounts and Python's stdlib.

Run only against a disposable development/test database. Accounts and drafts
remain in that database for inspection; this script never deletes real records.
"""

import http.cookiejar
import json
import os
import uuid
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


class Client:
    def __init__(self):
        self.jar = http.cookiejar.CookieJar()
        self.opener = build_opener(HTTPCookieProcessor(self.jar))

    def request(self, method, path, body=None, *, origin=WEB_ORIGIN, cookie=None):
        headers = {"Accept": "application/json"}
        if origin is not None:
            headers["Origin"] = origin
        if cookie is not None:
            headers["Cookie"] = cookie
        data = None
        if body is not None:
            data = json.dumps(body).encode("utf-8")
            headers["Content-Type"] = "application/json"
        req = Request(API_URL + path, data=data, headers=headers, method=method)
        try:
            response = self.opener.open(req, timeout=15)
        except HTTPError as exc:
            response = exc
        with response:
            raw = response.read()
            payload = json.loads(raw) if raw else None
            status = response.status
            result_headers = response.headers
        if path.startswith("/api/"):
            check("no-store" in result_headers.get("Cache-Control", ""),
                  f"{method} {path}: private response must prohibit caching")
        return status, payload, result_headers


def expect(client, method, path, status, body=None, **kwargs):
    actual, payload, headers = client.request(method, path, body, **kwargs)
    check(actual == status, f"{method} {path}: expected HTTP {status}, got {actual}")
    if status >= 400:
        check(isinstance(payload, dict) and isinstance(payload.get("error"), dict),
              f"{method} {path}: structured error required")
        check(bool(payload["error"].get("request_id")), "error request_id required")
    return payload, headers


def main():
    anonymous, alice, bob = Client(), Client(), Client()
    for path in ("/healthz", "/readyz"):
        expect(anonymous, "GET", path, 200)
    for path in ("/api/v1/me", "/api/v1/cases"):
        expect(anonymous, "GET", path, 401)

    suffix = uuid.uuid4().hex
    password = "Synthetic-only-password-2026!"
    account_a = {"email": f"smoke-a-{suffix}@example.invalid",
                 "password": password, "display_name": "Synthetic Reporter A"}
    account_b = {"email": f"smoke-b-{suffix}@example.invalid",
                 "password": password, "display_name": "Synthetic Reporter B"}
    expect(anonymous, "POST", "/api/v1/auth/register", 403, account_a, origin=None)
    expect(anonymous, "POST", "/api/v1/auth/login", 403, account_a,
           origin="https://untrusted.example.invalid")
    expect(anonymous, "POST", "/api/v1/auth/register", 400,
           {**account_a, "role": "admin"})
    profile_a, headers = expect(alice, "POST", "/api/v1/auth/register", 201, account_a)
    cookie_header = headers.get("Set-Cookie", "").lower()
    check("httponly" in cookie_header, "session cookie must be HttpOnly")
    check("samesite=" in cookie_header, "session cookie must set SameSite")
    check("password" not in profile_a["user"], "profile must not contain a password")
    check("password_hash" not in profile_a["user"], "profile must not contain a hash")
    profile_b, _ = expect(bob, "POST", "/api/v1/auth/register", 201, account_b)
    check(profile_a["user"]["id"] != profile_b["user"]["id"], "users must differ")
    me, _ = expect(alice, "GET", "/api/v1/me", 200)
    check(me["user"]["id"] == profile_a["user"]["id"], "session identity mismatch")

    draft = {"plate_raw": "А000АА00", "address_raw": "Тестовый город, Примерная улица, 1",
             "narrative": "Синтетическое сообщение о предполагаемом нарушении.",
             "captured_at": datetime.now(timezone.utc).isoformat()}
    expect(anonymous, "POST", "/api/v1/cases", 401, draft)
    expect(alice, "POST", "/api/v1/cases", 403, draft, origin=None)
    expect(alice, "POST", "/api/v1/cases", 403, draft,
           origin="https://untrusted.example.invalid")
    expect(alice, "POST", "/api/v1/cases", 400, {**draft, "plate_raw": ""})
    expect(alice, "POST", "/api/v1/cases", 400, {**draft, "captured_at": "not-a-time"})
    expect(alice, "POST", "/api/v1/cases", 400,
           {**draft, "creator_id": profile_b["user"]["id"]})
    first, _ = expect(alice, "POST", "/api/v1/cases", 201, draft)
    second, _ = expect(alice, "POST", "/api/v1/cases", 201, draft)
    first_id, second_id = first["case"]["id"], second["case"]["id"]
    check(first_id != second_id, "each draft must have a unique ID")
    check(first["case"]["status"] == "draft", "new case must be draft")
    detail, _ = expect(alice, "GET", f"/api/v1/cases/{first_id}", 200)
    check(detail["case"]["narrative"] == draft["narrative"], "draft persistence mismatch")
    listing, _ = expect(alice, "GET", "/api/v1/cases?limit=1&offset=0", 200)
    check(len(listing["items"]) == 1, "limit must be enforced")
    check(listing["next_offset"] == 1, "next page offset must be provided")
    following, _ = expect(alice, "GET", "/api/v1/cases?limit=1&offset=1", 200)
    check(len(following["items"]) == 1, "second page must contain remaining draft")
    check(following["items"][0]["id"] != listing["items"][0]["id"],
          "pagination must not repeat records")
    check(following["next_offset"] is None, "last page must end pagination")
    bob_list, _ = expect(bob, "GET", "/api/v1/cases", 200)
    check(bob_list["items"] == [], "reporter B must not see reporter A drafts")
    denied, _ = expect(bob, "GET", f"/api/v1/cases/{first_id}", 404)
    missing, _ = expect(bob, "GET", f"/api/v1/cases/{uuid.uuid4()}", 404)
    check(denied["error"]["code"] == missing["error"]["code"],
          "foreign and missing IDs must have indistinguishable error codes")
    check(denied["error"]["message"] == missing["error"]["message"],
          "foreign and missing IDs must have indistinguishable messages")

    expect(alice, "POST", "/api/v1/auth/logout", 403, origin=None)
    old_cookie = "; ".join(f"{cookie.name}={cookie.value}" for cookie in alice.jar)
    check(bool(old_cookie), "session cookie required for revocation test")
    expect(alice, "POST", "/api/v1/auth/logout", 204)
    expect(alice, "GET", "/api/v1/me", 401)
    expect(anonymous, "GET", "/api/v1/me", 401, cookie=old_cookie)
    expect(alice, "POST", "/api/v1/auth/login", 401,
           {"email": account_a["email"], "password": "Wrong-password-2026!"})
    expect(alice, "POST", "/api/v1/auth/login", 200,
           {"email": account_a["email"], "password": password})
    final, _ = expect(alice, "GET", "/api/v1/cases", 200)
    check({item["id"] for item in final["items"]} == {first_id, second_id},
          "drafts must persist after logout/login")
    expect(alice, "POST", "/api/v1/auth/logout", 204)
    expect(bob, "POST", "/api/v1/auth/logout", 204)
    print(f"PASS: {CHECKS} API assertions; authentication, persistence, pagination, "
          "owner isolation, CSRF, cookie policy and session revocation")


if __name__ == "__main__":
    main()
