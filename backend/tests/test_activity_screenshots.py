"""Screenshot collection requires all approvals and enforces short retention."""
from datetime import timedelta
from io import BytesIO

from cryptography.fernet import Fernet
from fastapi.testclient import TestClient
from PIL import Image
from sqlalchemy import select

from app.main import app, SessionLocal
from app.activity_screenshots import ActivityScreenshot, cleanup_expired, utcnow
from test_pay_people import seed, ORIGIN


def test_screenshot_requires_hr_policy_and_device_acknowledgement(monkeypatch,tmp_path):
    import app.activity_screenshots as screenshots
    monkeypatch.setenv("HRMS_SCREENSHOTS_ENABLED","true")
    monkeypatch.setenv("HRMS_SCREENSHOT_FERNET_KEY",Fernet.generate_key().decode())
    monkeypatch.setattr(screenshots,"UPLOAD_DIR",tmp_path)
    with TestClient(app) as client:
        _,_,employee,_=seed(client)
        invite=client.post("/activity-agent/invitations",headers=ORIGIN)
        assert invite.status_code==201,invite.text
        client.post("/auth/logout",headers=ORIGIN)
        registration=client.post("/activity-agent/register",json={
            "device_label":"QA-WORKSTATION",
            "invitation_code":invite.json()["invitation_code"]})
        assert registration.status_code==201,registration.text
        device_id=registration.json()["device_id"]
        authorization={"Authorization":"Bearer "+registration.json()["token"]}
        image=Image.new("RGB",(320,200),color="blue")
        out=BytesIO()
        image.save(out,format="JPEG",quality=80)
        files={"image":("capture.jpg",out.getvalue(),"image/jpeg")}
        def upload():
            return client.post("/activity-agent/screenshots",headers=authorization,files=files)
        assert upload().status_code==403 # still unassigned
        assert client.post("/activity-agent/screenshot-consent",headers=authorization,
                           json={"acknowledged":True}).status_code==403
        login=client.post("/auth/login",json={"email":"admin@example.com",
                                              "password":"test-admin-password-12345"})
        assert login.status_code==200
        assigned=client.post(f"/activity-agent/devices/{device_id}/assign",
                             headers=ORIGIN,json={"employee_id":employee})
        assert assigned.status_code==200
        assert upload().status_code==403 # HR not enabled
        policy=client.put(f"/activity-agent/devices/{device_id}/screenshot-policy",
                          headers=ORIGIN,json={"enabled":True})
        assert policy.status_code==200,policy.text
        # The desktop agent sends a bearer token without the logged-in admin's
        # session cookie. Log out to test real device-origin requests.
        client.post("/auth/logout",headers=ORIGIN)
        assert upload().status_code==403 # still waiting for employee acknowledgement
        accepted=client.post("/activity-agent/screenshot-consent",
                             headers=authorization,json={"acknowledged":True})
        assert accepted.status_code==200
        device_policy=client.get("/activity-agent/screenshot-policy",
                                 headers=authorization).json()
        assert device_policy["enabled"] and device_policy["interval_seconds"]==300
        created=upload()
        assert created.status_code==201,created.text
        assert upload().status_code==429 # frequency limit
        login=client.post("/auth/login",json={"email":"admin@example.com",
                                              "password":"test-admin-password-12345"})
        assert login.status_code==200
        metadata=client.get(f"/activity-agent/screenshots?device_id={device_id}")
        assert metadata.status_code==200
        shot=metadata.json()[0]
        fetched=client.get(f"/activity-agent/screenshots/{shot['id']}/image")
        assert fetched.status_code==200
        assert fetched.content==out.getvalue()
        assert fetched.headers["cache-control"]=="no-store, private"
        stored=list((tmp_path/"activity-screenshots").iterdir())
        assert len(stored)==1 and stored[0].read_bytes()!=out.getvalue()
        disabled=client.put(f"/activity-agent/devices/{device_id}/screenshot-policy",
                            headers=ORIGIN,json={"enabled":False})
        assert disabled.status_code==200
        client.post("/auth/logout",headers=ORIGIN)
        assert upload().status_code==403
        assert client.get(f"/activity-agent/screenshots?device_id={device_id}").status_code==401
        with SessionLocal() as db:
            row=db.scalar(select(ActivityScreenshot).where(ActivityScreenshot.id==shot["id"]))
            row.expires_at=utcnow()-timedelta(seconds=1)
            db.commit()
            assert cleanup_expired(db)==1
        assert not stored[0].exists()


def test_screenshot_global_switch_is_off_by_default(monkeypatch):
    monkeypatch.delenv("HRMS_SCREENSHOTS_ENABLED",raising=False)
    from app.activity_screenshots import global_enabled
    assert not global_enabled()
