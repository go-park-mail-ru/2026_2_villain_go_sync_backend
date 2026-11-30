#!/usr/bin/env python3
import argparse
import http.cookiejar
import json
import struct
import urllib.error
import urllib.parse
import urllib.request
import uuid
import zlib


class Client:
    def __init__(self, base):
        self.base = base
        self.cookies = http.cookiejar.CookieJar()
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(self.cookies))

    def request(self, method, path, code=200, payload=None, image=None, csrf=True):
        url = self.base + path
        headers = {"Origin": "http://localhost:8000"}
        data = None
        if csrf and (token := next((c.value for c in self.cookies if c.name == "csrf_token"), None)):
            headers["X-CSRF-Token"] = token
        if payload is not None:
            data = json.dumps(payload).encode()
            headers["Content-Type"] = "application/json"
        if image is not None:
            field, content = image
            boundary = uuid.uuid4().hex
            headers["Content-Type"] = f"multipart/form-data; boundary={boundary}"
            data = (
                f'--{boundary}\r\nContent-Disposition: form-data; name="{field}"; filename="image.png"\r\n'
                "Content-Type: image/png\r\n\r\n"
            ).encode() + content + f"\r\n--{boundary}--\r\n".encode()
        request = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            response = self.opener.open(request, timeout=15)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            body = response.read()
            if response.status != code:
                raise AssertionError(f"{method} {path}: expected {code}, got {response.status}: {body[:500]!r}")
            if response.headers.get("Access-Control-Allow-Origin") != "http://localhost:8000":
                raise AssertionError(f"{method} {path}: missing frontend CORS")
            if response.headers.get("Content-Type", "").startswith("application/json"):
                return json.loads(body).get("data")
            return body

    def get(self, path, code=200):
        return self.request("GET", path, code)


def png(red):
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", struct.pack(">IIBBBBB", 1, 1, 8, 2, 0, 0, 0))
        + chunk(b"IDAT", zlib.compress(bytes([0, red, 30, 40])))
        + chunk(b"IEND", b"")
    )


def register(base, role):
    client = Client(base)
    credentials = {"email": f"smoke-{uuid.uuid4().hex}@example.invalid", "password": "SmokeTest123+"}
    client.request("POST", "/api/register", 201, credentials | {"role": role})
    user = client.get("/api/me")
    assert user["role"] == role
    return client, credentials, user["id"]


def check_image(owner, guest, path, field):
    guest.get(path, 404)
    owner.request("PUT", f"/api/me/{field}", 204, image=(field, png(20)))
    assert guest.get(path) == png(20)
    owner.request("PUT", f"/api/me/{field}", 204, image=(field, png(90)))
    assert guest.get(path) == png(90)
    owner.request("DELETE", f"/api/me/{field}", 204)
    guest.get(path, 404)


def run(base):
    guest = Client(base)
    assert guest.get("/api/health") == {"status": "ok"}
    guest.request("OPTIONS", "/api/me", 204)
    seeker, seeker_credentials, seeker_id = register(base, "seeker")
    employer, _, employer_id = register(base, "employer")
    outsider, _, _ = register(base, "employer")
    seeker.request("POST", "/api/logout")
    seeker.get("/api/me", 401)
    seeker.request("POST", "/api/login", payload=seeker_credentials)
    seeker.request("POST", "/api/refresh")
    assert seeker.get("/api/me")["id"] == seeker_id
    assert {cookie.name for cookie in seeker.cookies} == {"access_token", "refresh_token", "csrf_token"}
    print("OK auth/register/login/refresh/logout and frontend CORS")

    seeker_profile = {"first_name": "Smoke", "last_name": "Seeker", "skills": [{"name": "Go"}]}
    employer_profile = {"company_name": "Smoke Company", "technologies": [{"name": "Go"}]}
    seeker.request("POST", "/api/profile/seeker", payload=seeker_profile)
    seeker.request("PUT", "/api/profile/seeker", payload=seeker_profile | {"city": "Moscow"})
    employer.request("POST", "/api/profile/employer", payload=employer_profile)
    outsider.request("POST", "/api/profile/employer", payload={"company_name": "Other Company"})
    employer.request("PUT", "/api/profile/employer", payload=employer_profile | {"description": "Smoke"})
    assert guest.get(f"/api/seekers/{seeker_id}")["city"] == "Moscow"
    assert guest.get(f"/api/employers/{employer_id}")["description"] == "Smoke"
    employer.request("PUT", "/api/profile/seeker", 403, seeker_profile)
    seeker.request("PUT", "/api/profile/employer", 403, employer_profile)
    seeker.request("PUT", "/api/profile/seeker", 403, seeker_profile, csrf=False)
    check_image(seeker, guest, f"/api/seekers/{seeker_id}/avatar", "avatar")
    check_image(employer, guest, f"/api/employers/{employer_id}/logo", "logo")
    seeker.request("PUT", "/api/me/avatar", 204, image=("avatar", png(120)))
    print("OK profile CRUD, roles, CSRF, avatar/logo upload/replace/download/delete")

    vacancy = {"title": "Smoke Vacancy", "description": "Build services", "responsibilities": "Develop", "requirements": "Go"}
    first = employer.request("POST", "/api/vacancies", 201, vacancy)
    second = employer.request("POST", "/api/vacancies", 201, vacancy | {"title": "Smoke Vacancy 2"})
    vacancy_id = first["id"]
    edited = employer.request("PATCH", f"/api/vacancies/{vacancy_id}", payload={"title": "Smoke Vacancy Edited", "category_ids": []})
    assert edited["title"] == "Smoke Vacancy Edited" and edited["categories"] == []
    outsider.request("PATCH", f"/api/vacancies/{vacancy_id}", 403, {"title": "Unauthorized"})
    seeker.request("POST", "/api/vacancies", 403, vacancy)

    cv = {
        "title": "Smoke Snapshot",
        "target_position": "Snapshot Developer",
        "description": "First submitted version",
        "skills": [{"name": "Go"}],
    }
    second_version = cv | {
        "title": "Smoke Second Version",
        "description": "Second submitted version",
        "skills": [{"name": "PostgreSQL"}],
    }
    first_resume = seeker.request("POST", "/api/resumes", 201, cv)
    second_resume = seeker.request("POST", "/api/resumes", 201, cv | {"title": "Smoke Second CV"})
    resume_id = first_resume["id"]
    second_resume_id = second_resume["id"]
    outsider.get(f"/api/resumes/{resume_id}", 403)
    resumes_path = f"/api/resumes?seeker_id={seeker_id}"
    assert employer.get(resumes_path) == []
    assert seeker.get(f"/api/resumes?seeker_id={seeker_id}")[0]["seeker_id"] == seeker_id
    print("OK vacancy create/edit and resume create/list with ownership checks")

    application = seeker.request("POST", f"/api/vacancies/{vacancy_id}/applications", 201, {"resume_id": resume_id})
    application_id = application["id"]
    seeker.request("POST", f"/api/vacancies/{vacancy_id}/applications", 409, {"resume_id": second_resume_id})
    original = f"/api/resumes/{resume_id}"
    assert employer.get(original)["id"] == resume_id
    assert [resume["id"] for resume in employer.get(resumes_path)] == [resume_id]
    employer.get(f"/api/resumes/{second_resume_id}", 403)
    outsider.get(original, 403)
    assert outsider.get(resumes_path) == []
    seeker.request("PUT", original, payload=second_version)
    second_application = seeker.request("POST", f'/api/vacancies/{second["id"]}/applications', 201, {"resume_id": resume_id})
    seeker.request("PUT", f"/api/resumes/{resume_id}", payload=cv | {"title": "Smoke Source Changed", "target_position": "Source Only Role", "salary_from": None, "skills": []})
    assert seeker.get(original)["title"] == "Smoke Source Changed"
    assert employer.get(original)["title"] == "Smoke Source Changed"
    [listed] = employer.get(resumes_path)
    assert listed["id"] == resume_id and listed["title"] == "Smoke Source Changed"

    employer_applications = "/api/employer/applications"
    vacancy_applicants = f"/api/vacancies/{vacancy_id}/applicants"
    assert outsider.get(employer_applications + "?query=smoke")["pagination"]["total"] == 0
    outsider.get(vacancy_applicants + "?query=smoke", 403)
    seeker.get(employer_applications + "?query=smoke", 403)
    for query in ("mOkE", "eEkEr", "mOkE sEe", "vAcAnCy eDi", "sNaPsHoT", "dEvElOp"):
        response = employer.get(vacancy_applicants + "?" + urllib.parse.urlencode({"query": query}))
        assert response["pagination"]["total"] == 1
        assert [item["application_id"] for item in response["items"]] == [application_id]
    for query in ("Source Only Role", "Smoke Source Changed", "%"):
        response = employer.get(vacancy_applicants + "?" + urllib.parse.urlencode({"query": query}))
        assert response["pagination"]["total"] == 0 and response["items"] == []
    unfiltered = employer.get(vacancy_applicants)
    assert employer.get(vacancy_applicants + "?query=") == unfiltered
    candidates = unfiltered["items"]
    assert candidates[0]["resume_title"] == "Smoke Snapshot"
    for key, value in cv.items():
        assert candidates[0]["resume_snapshot"][key] == value
    assert candidates[0]["resume_snapshot"]["captured_at"]
    assert candidates[0]["avatar_url"] == f"/api/seekers/{seeker_id}/avatar"
    filtered = employer.get(employer_applications + "?limit=1&query=Smoke%20Snapshot")
    assert filtered["pagination"]["total"] == 1 and filtered["pagination"]["next_cursor"] is None
    assert [item["application_id"] for item in filtered["items"]] == [application_id]
    first_page = employer.get(employer_applications + "?limit=1&query=dEvElOp")
    cursor = first_page["pagination"]["next_cursor"]
    assert first_page["pagination"]["total"] == 2 and cursor
    next_page = employer.get(employer_applications + "?limit=1&query=dEvElOp&" + urllib.parse.urlencode({"cursor": cursor}))
    pages = [first_page["items"][0], next_page["items"][0]]
    by_id = {item["application_id"]: item for item in pages}
    assert set(by_id) == {application_id, second_application["id"]}
    for expected_id, submitted in [(application_id, cv), (second_application["id"], second_version)]:
        assert by_id[expected_id]["resume_id"] == resume_id
        for key, value in submitted.items():
            assert by_id[expected_id]["resume_snapshot"][key] == value
    assert next_page["pagination"]["total"] == 2 and next_page["pagination"]["next_cursor"] is None
    assert seeker.get("/api/seeker/applications?limit=1")["pagination"]["total"] == 2

    seeker.request("DELETE", original, 204)
    seeker.get(original, 404)
    employer.get(original, 404)
    assert employer.get(resumes_path) == []
    for vacancy_ref, expected_id in [(vacancy_id, application_id), (second["id"], second_application["id"])]:
        (candidate,) = employer.get(f"/api/vacancies/{vacancy_ref}/applicants")["items"]
        assert candidate["application_id"] == expected_id
        assert candidate["resume_id"] is None
        assert candidate["resume_snapshot"] == by_id[expected_id]["resume_snapshot"]

    status_path = f"/api/employer/applications/{application_id}/status"
    outsider.request("PATCH", status_path, 404, {"status": "reviewing"})
    employer.request("PATCH", status_path, 400, {"status": "rejected"})
    status = employer.request("PATCH", status_path, payload={"status": "rejected", "reason_code": "skills_mismatch"})
    assert status["status"] == "rejected" and status["reason_code"] == "skills_mismatch"
    candidates = employer.get(f"/api/vacancies/{vacancy_id}/applicants")["items"]
    assert candidates[0]["reason_code"] == "skills_mismatch" and candidates[0]["status_history_id"]
    print("OK applications, duplicate with another resume, immutable snapshot, pagination, status and rejection reason")

    outsider.request("DELETE", f'/api/vacancies/{second["id"]}', 404)
    employer.request("DELETE", f'/api/vacancies/{second["id"]}', 204)
    guest.get(f'/api/vacancies/{second["id"]}', 404)
    seeker.request("DELETE", f"/api/resumes/{second_resume_id}", 204)
    seeker.get(f"/api/resumes/{second_resume_id}", 404)
    seeker.request("DELETE", "/api/me/avatar", 204)
    seeker.request("PUT", "/api/me/avatar", 204, image=("avatar", png(180)))
    print(f"OK cascade vacancy delete and resume delete; retained smoke application={application_id} seeker={seeker_id}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="Exercise a disposable HireNoon stack through its public API")
    parser.add_argument("--base-url", default="http://localhost:8080")
    run(parser.parse_args().base_url.rstrip("/"))
