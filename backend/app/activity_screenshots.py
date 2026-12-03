"""Optional, disclosed work-device screenshot reporting.

Disabled unless the server, HR device policy, and one-time employee
acknowledgement are all present. Image bytes are encrypted outside PostgreSQL.
"""
import io
import os
import uuid
from datetime import datetime, timedelta, timezone
from pathlib import Path
from fastapi import APIRouter, Depends, File, Header, HTTPException, UploadFile, Response
from pydantic import BaseModel
from cryptography.fernet import Fernet, InvalidToken
from PIL import Image, UnidentifiedImageError
from sqlalchemy import DateTime, ForeignKey, Integer, String, select
from sqlalchemy.orm import Mapped, Session, mapped_column

from .main import Base, Employee, UPLOAD_DIR, current_user, db_session
from .activity_agent import ActivityDevice, authenticated_device, require_hr, utcnow

router=APIRouter(prefix="/activity-agent",tags=["Activity screenshot pilot"])
KEEP_DAYS=7
MAX_BYTES=1024*1024
MIN_INTERVAL=120
CAPTURE_INTERVAL=300

class ActivityScreenshot(Base):
    __tablename__="activity_agent_screenshots"
    id:Mapped[int]=mapped_column(primary_key=True)
    device_id:Mapped[int]=mapped_column(ForeignKey("activity_agent_devices.id"),index=True)
    employee_id:Mapped[int]=mapped_column(ForeignKey("employees.id"))
    captured_at:Mapped[datetime]=mapped_column(DateTime(timezone=True))
    storage_key:Mapped[str]=mapped_column(String(120),unique=True)
    byte_size:Mapped[int]=mapped_column(Integer)
    expires_at:Mapped[datetime]=mapped_column(DateTime(timezone=True))

class ScreenshotPolicy(BaseModel):
    enabled:bool

class ScreenshotConsent(BaseModel):
    acknowledged:bool

def global_enabled():
    if os.getenv("HRMS_SCREENSHOTS_ENABLED","false").lower() not in ("true","1","yes"):
        return False
    try:
        cipher()  # Fail closed: never request a capture if encrypted storage is unavailable.
        return True
    except HTTPException:
        return False

def cipher():
    secret=os.getenv("HRMS_SCREENSHOT_FERNET_KEY","")
    if not secret:
        raise HTTPException(503,"Screenshot encryption key is not configured.")
    try:
        return Fernet(secret.encode("ascii"))
    except (ValueError,TypeError):
        raise HTTPException(503,"Screenshot encryption key is invalid.")

def screenshot_directory():
    folder=UPLOAD_DIR/"activity-screenshots"
    folder.mkdir(parents=True,exist_ok=True,mode=0o700)
    return folder

def eligible(device,db):
    employee=db.get(Employee,device.employee_id) if device.employee_id else None
    return bool(employee and employee.status=="active" and not device.revoked)

def allowed(device,db):
    return bool(global_enabled() and eligible(device,db) and
                device.screenshot_enabled and device.screenshot_consent_at)

def cleanup_expired(db:Session):
    """Worker-owned deletion, plus listing/upload fallback for timely expiry."""
    expired=db.scalars(select(ActivityScreenshot).where(
        ActivityScreenshot.expires_at<=utcnow()).limit(250).with_for_update(skip_locked=True)).all()
    for row in expired:
        (UPLOAD_DIR/"activity-screenshots"/Path(row.storage_key).name).unlink(missing_ok=True)
        db.delete(row)
    if expired:
        db.commit()
    return len(expired)

@router.put("/devices/{device_id}/screenshot-policy")
def set_policy(device_id:int,payload:ScreenshotPolicy,user:Employee=Depends(current_user),
               db:Session=Depends(db_session)):
    require_hr(user)
    if payload.enabled and not global_enabled():
        raise HTTPException(503,"Screenshot storage is disabled or its encryption key is missing. Ask an administrator to configure screenshot storage.")
    device=db.get(ActivityDevice,device_id)
    if not device or device.revoked or not eligible(device,db):
        raise HTTPException(404,"Assigned device not found.")
    device.screenshot_enabled=payload.enabled
    if not payload.enabled:
        # Require fresh acknowledgement if HR subsequently re-enables capture.
        device.screenshot_consent_at=None
    from .people_operations import audit
    audit(db,user,"activity_device",device.id,"screenshots_enabled" if payload.enabled else "screenshots_disabled")
    db.commit()
    return {"device_id":device.id,"enabled":device.screenshot_enabled,
            "acknowledged":bool(device.screenshot_consent_at)}

@router.post("/screenshot-consent")
def consent(payload:ScreenshotConsent,authorization:str|None=Header(default=None),
            db:Session=Depends(db_session)):
    device=authenticated_device(authorization,db)
    if not eligible(device,db):raise HTTPException(403,"Device not assigned.")
    if payload.acknowledged and not device.screenshot_enabled:
        raise HTTPException(403,"HR has not enabled screenshot capture.")
    device.screenshot_consent_at=utcnow() if payload.acknowledged else None
    db.commit()
    return {"acknowledged":bool(device.screenshot_consent_at)}

@router.get("/screenshot-policy")
def get_policy(authorization:str|None=Header(default=None),
               db:Session=Depends(db_session)):
    device=authenticated_device(authorization,db)
    return {"enabled":allowed(device,db),"hr_enabled":bool(global_enabled() and device.screenshot_enabled),
            "acknowledged":bool(device.screenshot_consent_at),
            "interval_seconds":CAPTURE_INTERVAL,
            "notice":"Periodic screenshots of the company work desktop, stored for up to 7 days. Sensitive data may appear; contact HR for policy and access details."}

@router.post("/screenshots",status_code=201)
async def upload_screenshot(image:UploadFile=File(...),
                            authorization:str|None=Header(default=None),
                            db:Session=Depends(db_session)):
    device=authenticated_device(authorization,db)
    if not allowed(device,db):raise HTTPException(403,"Screenshot reporting not authorized.")
    if image.content_type!="image/jpeg":raise HTTPException(415,"JPEG images only.")
    # Read one extra byte, not unbounded uploads into RAM.
    raw=await image.read(MAX_BYTES+1)
    if len(raw)>MAX_BYTES or len(raw)<100:
        raise HTTPException(413,"Screenshot must be between 100 bytes and 1 MiB.")
    try:
        with Image.open(io.BytesIO(raw)) as img:
            if img.format!="JPEG" or img.width>3840 or img.height>2160 or img.width<100 or img.height<100:
                raise ValueError("Invalid screenshot dimensions or type")
            img.verify()
    except (UnidentifiedImageError,ValueError,OSError):
        raise HTTPException(422,"Invalid JPEG screenshot.")
    recent=db.scalar(select(ActivityScreenshot).where(
        ActivityScreenshot.device_id==device.id).order_by(ActivityScreenshot.captured_at.desc()).limit(1))
    if recent:
        timestamp=recent.captured_at
        if timestamp.tzinfo is None:timestamp=timestamp.replace(tzinfo=timezone.utc)
        if (utcnow()-timestamp).total_seconds()<MIN_INTERVAL:
            raise HTTPException(429,"Screenshots limited to one every two minutes.")
    encrypted=cipher().encrypt(raw)
    name=uuid.uuid4().hex+".enc"
    folder=screenshot_directory()
    path=folder/name
    # Exclusive create; neither public URL nor arbitrary filename accepted.
    with open(path,"xb") as dest:
        os.chmod(path,0o600)
        dest.write(encrypted)
    timestamp=utcnow()
    row=ActivityScreenshot(device_id=device.id,employee_id=device.employee_id,
                           captured_at=timestamp,expires_at=timestamp+timedelta(days=KEEP_DAYS),
                           byte_size=len(raw),storage_key=name)
    try:
        db.add(row)
        db.commit()
        db.refresh(row)
    except Exception:
        db.rollback()
        path.unlink(missing_ok=True)
        raise
    return {"id":row.id,"captured_at":row.captured_at,"expires_at":row.expires_at}

@router.get("/screenshots/days")
def screenshot_days(device_id:int,tz_offset_minutes:int=0,
                    user:Employee=Depends(current_user),
                    db:Session=Depends(db_session)):
    """List retained screenshot dates and counts, without reading image bytes.

    Offset is minutes east of UTC (supplied by the HR browser); dates are
    grouped by the viewer's local calendar day. Images remain HR-only.
    """
    require_hr(user)
    if tz_offset_minutes<-840 or tz_offset_minutes>840:
        raise HTTPException(422,"Invalid timezone offset.")
    cleanup_expired(db)
    captured=db.scalars(select(ActivityScreenshot.captured_at).where(
        ActivityScreenshot.device_id==device_id,
        ActivityScreenshot.expires_at>utcnow()).order_by(
        ActivityScreenshot.captured_at.desc())).all()
    zone=timezone(timedelta(minutes=tz_offset_minutes))
    counts={}
    for timestamp in captured:
        if timestamp.tzinfo is None:
            timestamp=timestamp.replace(tzinfo=timezone.utc)
        day=timestamp.astimezone(zone).date().isoformat()
        counts[day]=counts.get(day,0)+1
    return [{"date":day,"count":counts[day]} for day in sorted(counts,reverse=True)]


@router.get("/screenshots")
def list_screenshots(device_id:int,limit:int=30,offset:int=0,
                     start_at:datetime|None=None,end_at:datetime|None=None,
                     user:Employee=Depends(current_user),
                     db:Session=Depends(db_session)):
    require_hr(user)
    if limit<1 or limit>100:raise HTTPException(422,"Limit must be 1 to 100.")
    if offset<0 or offset>10000:raise HTTPException(422,"Invalid screenshot page.")
    if (start_at and start_at.tzinfo is None) or (end_at and end_at.tzinfo is None):
        raise HTTPException(422,"Date filters must include a timezone.")
    if start_at and end_at and start_at>=end_at:
        raise HTTPException(422,"Invalid date range.")
    cleanup_expired(db)
    query=select(ActivityScreenshot).where(
        ActivityScreenshot.device_id==device_id,
        ActivityScreenshot.expires_at>utcnow())
    if start_at:
        query=query.where(ActivityScreenshot.captured_at>=start_at)
    if end_at:
        query=query.where(ActivityScreenshot.captured_at<end_at)
    records=db.scalars(query.order_by(
        ActivityScreenshot.captured_at.desc(),ActivityScreenshot.id.desc())
        .offset(offset).limit(limit)).all()
    return [{"id":r.id,"device_id":r.device_id,"employee_id":r.employee_id,
             "captured_at":r.captured_at,"expires_at":r.expires_at} for r in records]

@router.get("/screenshots/{screenshot_id}/image")
def view_screenshot(screenshot_id:int,user:Employee=Depends(current_user),
                    db:Session=Depends(db_session)):
    require_hr(user)
    row=db.get(ActivityScreenshot,screenshot_id)
    expires=row.expires_at.replace(tzinfo=timezone.utc) if row and row.expires_at.tzinfo is None else (row.expires_at.astimezone(timezone.utc) if row else utcnow())
    if not row or expires<=utcnow():
        raise HTTPException(404,"Screenshot expired or not found.")
    path=UPLOAD_DIR/"activity-screenshots"/Path(row.storage_key).name
    try:
        payload=cipher().decrypt(path.read_bytes())
    except (FileNotFoundError,InvalidToken):
        raise HTTPException(404,"Screenshot unavailable.")
    # Preserve a server-side audit trail for every HR access to sensitive images.
    from .people_operations import audit
    audit(db,user,"activity_screenshot",row.id,"viewed",f"Device {row.device_id}")
    db.commit()
    # No publicly addressable image path and no cache.
    return Response(payload,media_type="image/jpeg",headers={
        "Cache-Control":"no-store, private","X-Content-Type-Options":"nosniff"})
