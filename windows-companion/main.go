//go:build windows

// JellyGit Activity Companion v0.8.3: automatic tray monitoring with reason-gated exit.
// Foreground-app tracking and optional, explicitly acknowledged work-screen captures.
package main

import (
	"bytes"
	"encoding/json"
 "image"
 "image/jpeg"
 "mime/multipart"
 "net/textproto"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
    "runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                        = syscall.NewLazyDLL("user32.dll")
	kernel32                      = syscall.NewLazyDLL("kernel32.dll")
	shell32                       = syscall.NewLazyDLL("shell32.dll")
	procRegisterClassEx           = user32.NewProc("RegisterClassExW")
	procCreateWindowEx            = user32.NewProc("CreateWindowExW")
	procDefWindowProc             = user32.NewProc("DefWindowProcW")
	procGetMessage                = user32.NewProc("GetMessageW")
	procTranslateMessage          = user32.NewProc("TranslateMessage")
	procDispatchMessage           = user32.NewProc("DispatchMessageW")
	procPostQuitMessage           = user32.NewProc("PostQuitMessage")
	procDestroyWindow             = user32.NewProc("DestroyWindow")
	procSetWindowText             = user32.NewProc("SetWindowTextW")
	procGetWindowText             = user32.NewProc("GetWindowTextW")
	procShowWindow                = user32.NewProc("ShowWindow")
	procSetForegroundWindow       = user32.NewProc("SetForegroundWindow")
	procSetTimer                  = user32.NewProc("SetTimer")
	procKillTimer                 = user32.NewProc("KillTimer")
	procGetLastInputInfo          = user32.NewProc("GetLastInputInfo")
	procGetForegroundWindow       = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId  = user32.NewProc("GetWindowThreadProcessId")
	procMessageBox                = user32.NewProc("MessageBoxW")
	procLoadIcon                  = user32.NewProc("LoadIconW")
	procGetModuleHandle           = kernel32.NewProc("GetModuleHandleW")
 procPostMessage               = user32.NewProc("PostMessageW")
 procEnableWindow              = user32.NewProc("EnableWindow")
 procGetSystemMetrics          = user32.NewProc("GetSystemMetrics")
 procGetDC                     = user32.NewProc("GetDC")
 procReleaseDC                 = user32.NewProc("ReleaseDC")
 gdi32 = syscall.NewLazyDLL("gdi32.dll")
 procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
 procDeleteDC = gdi32.NewProc("DeleteDC")
 procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
 procSelectObject = gdi32.NewProc("SelectObject")
 procDeleteObject = gdi32.NewProc("DeleteObject")
 procBitBlt = gdi32.NewProc("BitBlt")
 procGetDIBits = gdi32.NewProc("GetDIBits")
	procGetTickCount              = kernel32.NewProc("GetTickCount")
	procOpenProcess               = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle               = kernel32.NewProc("CloseHandle")
	procCreateMutex               = kernel32.NewProc("CreateMutexW")
	procShellNotifyIcon           = shell32.NewProc("Shell_NotifyIconW")
)

const (
	wmCreate            = 0x0001
	wmDestroy           = 0x0002
	wmCommand           = 0x0111
	wmTimer             = 0x0113
	wmClose             = 0x0010
	wmTray              = 0x8001
 wmExitComplete      = 0x8002
	wmLButtonUp         = 0x0202
	wmRButtonUp         = 0x0205
	wsOverlappedWindow  = 0x00CF0000
	wsVisible           = 0x10000000
	wsChild             = 0x40000000
	wsBorder            = 0x00800000
	esMultiline         = 0x0004
	btnExit             = 1002
	btnConfirm          = 1003
	btnCancel           = 1004
 btnScreenConsent   = 1005
 btnScreenDecline   = 1006
	swHide              = 0
	swShow              = 5
	nifMessage          = 1
	nifIcon             = 2
	nifTip              = 4
	nimAdd              = 0
	nimModify           = 1
	nimDelete           = 2
	processQueryLimited = 0x1000
)

type point struct{ X, Y int32 }
type msg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	LPrivate       uint32
}
type wndClass struct {
	CbSize                                                             uint32
	Style                                                              uint32
	WndProc                                                            uintptr
	ClsExtra, WndExtra                                                 int32
	Instance, Icon, Cursor, Background, MenuName, ClassName, IconSmall uintptr
}
type lastInput struct {
	CbSize uint32
	DwTime uint32
}
type notifyIcon struct {
	CbSize          uint32
	Hwnd            uintptr
	UID             uint32
	Flags           uint32
	CallbackMessage uint32
	HIcon           uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	Guid            [16]byte
	BalloonIcon     uintptr
}
type config struct {
	APIURL         string `json:"api_url"`
	DeviceToken    string `json:"device_token"`
	EmployeeID     int    `json:"employee_id,omitempty"`
	InvitationCode string `json:"invitation_code,omitempty"`
 ScreenshotsPaused bool `json:"screenshots_paused,omitempty"`
}
type payload struct {
	State         string           `json:"state"`
	ActiveSeconds int64            `json:"active_seconds"`
	IdleSeconds   int64            `json:"idle_seconds"`
	ExitReason    string           `json:"exit_reason,omitempty"`
	Apps          map[string]int64 `json:"apps"`
}

var hwnd, statusText, reasonText, reasonEdit, confirmButton, cancelButton, exitButton uintptr
var screenshotInfo, screenshotAgree, screenshotDecline uintptr
var active, quitPrompt, exiting bool
var exitSending bool
var exitResult = make(chan error, 1)
var screenshotPolicyResult = make(chan capturePolicy, 1)
type consentResult struct {
 acknowledged bool
 err error
}
var screenshotConsentResult = make(chan consentResult, 1)
var screenshotUploadResult = make(chan error, 1)
var screenshotPolicyBusy, screenshotConsentBusy, screenshotUploadBusy bool
var screenshotAllowed, screenshotHRApproved, screenshotAcknowledged bool
var lastScreenshotPolicyPoll, lastScreenshotAttempt time.Time
var activeSecs, idleSecs int64
var appSecs = map[string]int64{}
var currentDate = time.Now().Format("2006-01-02")
var lastTick = time.Now()
var lastBeat = time.Time{}
var lastBeatSuccess = time.Time{}
var heartbeatBusy bool
var heartbeatFailures int
var heartbeatResults = make(chan error, 1)

const defaultAPIURL = "https://api-hrms.jellygit.com"

var cfg config
var registrationReady bool
var registrationBusy bool
var registrationResults = make(chan error, 1)
var nextRegistration time.Time
var lastStatusAssigned bool

var icon notifyIcon
var client = &http.Client{Timeout: 6 * time.Second}
type assignmentCheck struct {
 assigned bool
 confirmed bool
 problem string
}
var assignmentResult = make(chan assignmentCheck, 1)
var assignmentPolling bool
var lastAssignmentCheck time.Time

func ptr(s string) uintptr        { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }
func setText(h uintptr, s string) { procSetWindowText.Call(h, ptr(s)) }
func getText(h uintptr) string {
	b := make([]uint16, 1100)
	procGetWindowText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}
func dataDir() string {
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		root = os.TempDir()
	}
	return filepath.Join(root, "JellyGitActivity")
}
func loadConfig() error {
	cfg.APIURL = defaultAPIURL
	raw, err := os.ReadFile(filepath.Join(dataDir(), "config.json"))
	if err == nil {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return fmt.Errorf("Saved device settings are invalid: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("Cannot read device settings: %w", err)
	}
	// Do not redirect the companion to an arbitrary server.
	if strings.TrimRight(cfg.APIURL, "/") != defaultAPIURL {
		return fmt.Errorf("Device API host is not trusted")
	}
	if cfg.DeviceToken != "" {
		registrationReady = true
	}
	return nil
}
func saveConfig() error {
	if err := os.MkdirAll(dataDir(), 0700); err != nil {
		return err
	}
	content, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	name := filepath.Join(dataDir(), "config.json")
	temp, err := os.CreateTemp(dataDir(), "device-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err = temp.Write(content); err != nil {
		temp.Close()
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), name)
}
func registerDevice() error {
	// A server token may already exist if the earlier save failed; avoid
	// creating multiple pending devices while retrying local storage.
	if cfg.DeviceToken != "" {
		return saveConfig()
	}
	name, err := os.Hostname()
	if err != nil || len(name) < 3 {
		name = "Windows workstation"
	}
	if len(name) > 120 {
		name = name[:120]
	}
	b, _ := json.Marshal(map[string]string{"device_label": name})
	req, err := http.NewRequest("POST", defaultAPIURL+"/activity-agent/register-auto", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != 201 {
		return fmt.Errorf("Device registration HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var result struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return err
	}
	if len(result.Token) < 32 {
		return fmt.Errorf("HRMS returned an invalid device credential")
	}
	cfg.DeviceToken = result.Token
	return saveConfig()
}
func registerAsync() {
	err := registerDevice()
	select {
	case registrationResults <- err:
	default:
	}
}
func checkAssignmentAsync() {
 check := assignmentCheck{}
 req, err := http.NewRequest("GET", strings.TrimRight(cfg.APIURL, "/")+"/activity-agent/status", nil)
 if err == nil {
  req.Header.Set("Authorization", "Bearer "+cfg.DeviceToken)
  resp, requestErr := client.Do(req)
  if requestErr != nil {
   check.problem = "HRMS assignment service unreachable"
  } else {
   if resp.StatusCode == 200 {
    var result struct { Assigned bool `json:"assigned"` }
    if decodeErr:=json.NewDecoder(io.LimitReader(resp.Body,4096)).Decode(&result);decodeErr==nil {
     check.confirmed=true
     check.assigned=result.Assigned
    } else { check.problem="Invalid assignment response" }
   } else if resp.StatusCode==401 || resp.StatusCode==403 {
    check.confirmed=true
    check.problem=fmt.Sprintf("Assignment rejected (HTTP %d)",resp.StatusCode)
   } else {check.problem=fmt.Sprintf("Assignment service HTTP %d",resp.StatusCode)}
   io.Copy(io.Discard,io.LimitReader(resp.Body,1024))
   resp.Body.Close()
  }
 } else {check.problem="Unable to build assignment request"}
 select {case assignmentResult<-check:default:}
}
func sendBeat(state, reason string) error {
 return sendBeatPayload(payload{State:state,ActiveSeconds:activeSecs,IdleSeconds:idleSecs,ExitReason:reason,Apps:copyAppSecs()})
}
func sendBeatPayload(data payload) error {
 b, _ := json.Marshal(data)
	url := strings.TrimRight(cfg.APIURL, "/") + "/activity-agent/heartbeat"
	req, err := http.NewRequest("POST", url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.DeviceToken)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != 200 {
		return fmt.Errorf("HRMS heartbeat returned HTTP %d", resp.StatusCode)
	}
	return nil
}
// Connection diagnostics exclude tokens, app names, and employee identifiers.
func connectionLog(message string) {
 dir:=dataDir()
 if os.MkdirAll(dir,0700)!=nil{return}
 path:=filepath.Join(dir,"connection.log")
 if info,err:=os.Stat(path);err==nil&&info.Size()>64*1024 {
  _=os.Rename(path,filepath.Join(dir,"connection.previous.log"))
 }
 out,err:=os.OpenFile(path,os.O_APPEND|os.O_CREATE|os.O_WRONLY,0600)
 if err!=nil{return}
 defer out.Close()
 _,_=fmt.Fprintf(out,"%s %s\n",time.Now().Format(time.RFC3339),message)
}
func formatHeartbeatTime(t time.Time) string {
 if t.IsZero(){return "not yet received"}
 return t.Format("2006-01-02 15:04:05")
}
func copyAppSecs() map[string]int64 {
	out := make(map[string]int64, len(appSecs))
	for k, v := range appSecs {
		out[k] = v
	}
	return out
}
func foregroundApp() string {
	w, _, _ := procGetForegroundWindow.Call()
	if w == 0 {
		return "unknown"
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(w, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return "unknown"
	}
	h, _, _ := procOpenProcess.Call(processQueryLimited, 0, uintptr(pid))
	if h == 0 {
		return "protected"
	}
	defer procCloseHandle.Call(h)
	b := make([]uint16, 1024)
	length := uint32(len(b))
	ok, _, _ := procQueryFullProcessImageName.Call(h, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&length)))
	if ok == 0 {
		return "protected"
	}
	return strings.TrimSuffix(strings.ToLower(filepath.Base(syscall.UTF16ToString(b[:length]))), ".exe")
}
func idleDuration() time.Duration {
	p := lastInput{CbSize: uint32(unsafe.Sizeof(lastInput{}))}
	ok, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&p)))
	if ok == 0 {
		return 0
	}
	tick, _, _ := procGetTickCount.Call()
	return time.Duration(uint32(tick)-p.DwTime) * time.Millisecond
}
func makeControl(class, title string, x, y, w, h int32, id int, style uint32) uintptr {
	handle, _, _ := procCreateWindowEx.Call(0, ptr(class), ptr(title), uintptr(wsChild|wsVisible|style), uintptr(x), uintptr(y), uintptr(w), uintptr(h), hwnd, uintptr(id), 0, 0)
	return handle
}
func dialog(s string) { procMessageBox.Call(hwnd, ptr(s), ptr("JellyGit Work Connect"), 0x40) }
func configureScreenshotUI() {
 mode:=uintptr(swHide)
 if screenshotHRApproved {mode=swShow}
 procShowWindow.Call(screenshotInfo,mode)
 // Show the notice controls only until the first acknowledgement.
 // HR manages policy thereafter; employees can still explicitly exit.
 wantAgree:=screenshotHRApproved && (!screenshotAcknowledged || cfg.ScreenshotsPaused)
 wantDecline:=screenshotHRApproved && !screenshotAcknowledged
 if wantAgree {setText(screenshotAgree,"Allow work screenshots")}
 setText(screenshotDecline,"Not now")
 if wantAgree {procShowWindow.Call(screenshotAgree,swShow)} else {procShowWindow.Call(screenshotAgree,swHide)}
 if wantDecline {procShowWindow.Call(screenshotDecline,swShow)} else {procShowWindow.Call(screenshotDecline,swHide)}
}
func configureExitUI(show bool) {
	mode := swHide
	if show {
		mode = swShow
	}
	for _, h := range []uintptr{reasonText, reasonEdit, confirmButton, cancelButton} {
		procShowWindow.Call(h, uintptr(mode))
	}
	procShowWindow.Call(exitButton, uintptr(swShow))
	quitPrompt = show
}
func showWindow() { procShowWindow.Call(hwnd, swShow); procSetForegroundWindow.Call(hwnd) }
func iconChange(added bool) {
	operation := uintptr(nimAdd)
	if !added {
		operation = nimDelete
	}
	procShellNotifyIcon.Call(operation, uintptr(unsafe.Pointer(&icon)))
}
func updateTrayTip(message string) {
	for i := range icon.Tip {
		icon.Tip[i] = 0
	}
	copy(icon.Tip[:], syscall.StringToUTF16(message))
	procShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&icon)))
}

type capturePolicy struct {
 Enabled bool `json:"enabled"`
 HREnabled bool `json:"hr_enabled"`
 Acknowledged bool `json:"acknowledged"`
 IntervalSeconds int `json:"interval_seconds"`
}
func readScreenshotPolicy() {
 policy:=capturePolicy{}
 req,err:=http.NewRequest("GET",defaultAPIURL+"/activity-agent/screenshot-policy",nil)
 if err==nil {
  req.Header.Set("Authorization","Bearer "+cfg.DeviceToken)
  resp,requestErr:=client.Do(req)
  if requestErr==nil {
   if resp.StatusCode==200 {
    _=json.NewDecoder(io.LimitReader(resp.Body,4096)).Decode(&policy)
   }
   resp.Body.Close()
  }
 }
 select{case screenshotPolicyResult<-policy:default:}
}
func saveScreenshotConsent(acknowledged bool) {
 req,err:=http.NewRequest("POST",defaultAPIURL+"/activity-agent/screenshot-consent",strings.NewReader(fmt.Sprintf(`{"acknowledged":%t}`,acknowledged)))
 if err==nil {
  req.Header.Set("Authorization","Bearer "+cfg.DeviceToken)
  req.Header.Set("Content-Type","application/json")
  resp,requestErr:=client.Do(req)
  err=requestErr
  if err==nil{
   if resp.StatusCode!=200 {err=fmt.Errorf("Screenshot acknowledgement HTTP %d",resp.StatusCode)}
   io.Copy(io.Discard,io.LimitReader(resp.Body,2048))
   resp.Body.Close()
  }
 }
 select{case screenshotConsentResult<-consentResult{acknowledged:acknowledged,err:err}:default:}
}
type bitmapHeader struct{
 Size uint32
 Width int32
 Height int32
 Planes uint16
 BitCount uint16
 Compression uint32
 SizeImage uint32
 XPelsPerMeter int32
 YPelsPerMeter int32
 ClrUsed uint32
 ClrImportant uint32
}
type bitmapInfo struct {
 Header bitmapHeader
 Colors [1]uint32
}
func screenshotForegroundAllowed() bool {
 // Best-effort exclusions. Window-level titles and sensitive browser tabs
 // are not reliably identifiable by a native agent.
 switch foregroundApp() {
 case "unknown","protected","logonui","lockapp","credentialuibroker",
      "1password","bitwarden","keepass","keepassxc","authy","signal","whatsapp":
  return false
 }
 return true
}
func captureWorkScreen() ([]byte,error) {
 width,_,_:=procGetSystemMetrics.Call(0)
 height,_,_:=procGetSystemMetrics.Call(1)
 if width==0||height==0||width>8192||height>8192 {return nil,errors.New("Screen size unavailable")}
 w,h:=int(width),int(height)
 desktop,_,_:=procGetDC.Call(0)
 if desktop==0 {return nil,errors.New("Windows desktop unavailable")}
 defer procReleaseDC.Call(0,desktop)
 mem,_,_:=procCreateCompatibleDC.Call(desktop)
 if mem==0{return nil,errors.New("Cannot create capture DC")}
 defer procDeleteDC.Call(mem)
 bmp,_,_:=procCreateCompatibleBitmap.Call(desktop,width,height)
 if bmp==0{return nil,errors.New("Cannot allocate capture bitmap")}
 defer procDeleteObject.Call(bmp)
 old,_,_:=procSelectObject.Call(mem,bmp)
 if old==0{return nil,errors.New("Cannot select capture bitmap")}
 ok,_,_:=procBitBlt.Call(mem,0,0,width,height,desktop,0,0,0x00CC0020)
 if ok==0{return nil,errors.New("Windows screen capture failed")}
 procSelectObject.Call(mem,old)
 info:=bitmapInfo{Header:bitmapHeader{Size:40,Width:int32(w),Height:-int32(h),Planes:1,BitCount:32}}
 pixels:=make([]byte,w*h*4)
 if count,_,_:=procGetDIBits.Call(mem,bmp,0,height,uintptr(unsafe.Pointer(&pixels[0])),uintptr(unsafe.Pointer(&info)),0);count==0{
  return nil,errors.New("Windows pixel read failed")
 }
 targetW,targetH:=w,h
 if targetW>1280 {
  targetH=targetH*1280/targetW
  targetW=1280
 }
 if targetH>720 {
  targetW=targetW*720/targetH
  targetH=720
 }
 if targetW<100||targetH<100{return nil,errors.New("Screen too small")}
 output:=image.NewRGBA(image.Rect(0,0,targetW,targetH))
 for y:=0;y<targetH;y++ {
  sy:=y*h/targetH
  for x:=0;x<targetW;x++ {
   sx:=x*w/targetW
   source:=(sy*w+sx)*4
   dest:=y*output.Stride+x*4
   output.Pix[dest]=pixels[source+2]
   output.Pix[dest+1]=pixels[source+1]
   output.Pix[dest+2]=pixels[source]
   output.Pix[dest+3]=255
  }
 }
 var buf bytes.Buffer
 if err:=jpeg.Encode(&buf,output,&jpeg.Options{Quality:55});err!=nil{return nil,err}
 if buf.Len()>1024*1024{return nil,errors.New("Screenshot exceeds configured upload limit")}
 return buf.Bytes(),nil
}
func sendScreenshot() {
 raw,err:=captureWorkScreen()
 if err==nil{
  var body bytes.Buffer
  writer:=multipart.NewWriter(&body)
  var part io.Writer
  headers:=make(textproto.MIMEHeader)
   headers.Set("Content-Disposition",`form-data; name="image"; filename="work-screen.jpg"`)
   headers.Set("Content-Type","image/jpeg")
   part,err=writer.CreatePart(headers)
  if err==nil {
   _,err=part.Write(raw)
  }
  if err==nil {err=writer.Close()}
  if err==nil{
   var req *http.Request
   req,err=http.NewRequest("POST",defaultAPIURL+"/activity-agent/screenshots",&body)
   if err==nil{
    req.Header.Set("Authorization","Bearer "+cfg.DeviceToken)
    req.Header.Set("Content-Type",writer.FormDataContentType())
    resp,requestErr:=client.Do(req)
    err=requestErr
    if err==nil {
     if resp.StatusCode!=201 {err=fmt.Errorf("Screenshot upload HTTP %d",resp.StatusCode)}
     io.Copy(io.Discard,io.LimitReader(resp.Body,1024))
     resp.Body.Close()
    }
   }
  }
 }
 // Diagnostic status only: never log screenshots, device tokens or response bodies.
 if err!=nil {
  switch {
  case strings.HasPrefix(err.Error(),"Screenshot upload HTTP "):
   connectionLog(err.Error())
  case strings.Contains(err.Error(),"Screenshot exceeds configured upload limit"):
   connectionLog("Screenshot exceeds 1 MiB limit")
  case strings.Contains(err.Error(),"Screen") || strings.Contains(err.Error(),"screen") ||
       strings.Contains(err.Error(),"capture") || strings.Contains(err.Error(),"pixel") ||
       strings.Contains(err.Error(),"bitmap"):
   connectionLog("Screenshot capture failed: "+err.Error())
  default:
   connectionLog("Screenshot network or encoding failure; inspect API access logs")
  }
 }
 select{case screenshotUploadResult<-err:default:}
}

func tick() {
	now := time.Now()
	if !registrationReady {
		select {
		case err := <-registrationResults:
			registrationBusy = false
			if err != nil {
				setText(statusText, "Cannot contact HRMS yet. Waiting and retrying registration.\r\n"+err.Error())
				updateTrayTip("JellyGit Work Connect - Registration retry")
			} else {
				registrationReady = true
				setText(statusText, "Laptop registered. Waiting for HR to assign and approve monitoring.\r\nNo activity data is being collected.")
				updateTrayTip("JellyGit Work Connect - Pending HR assignment")
			}
		default:
		}
		if !registrationReady && !registrationBusy && !now.Before(nextRegistration) {
			nextRegistration = now.Add(30 * time.Second)
			registrationBusy = true
			go registerAsync()
		}
		return
	}
	select {
	case check := <-assignmentResult:
  assignmentPolling=false
  if !check.confirmed {
   // A temporary network/server failure cannot revoke a confirmed assignment.
   connectionLog("Assignment check temporary failure: "+check.problem)
  } else if !check.assigned {
   if active {connectionLog("Monitoring paused: assignment no longer authorized")}
   active=false
   setText(statusText,"Monitoring paused. HRMS has not authorized this device.\r\n"+check.problem)
   updateTrayTip("JellyGit Work Connect - Not assigned")
  } else if !active {
   active=true
   lastTick=now
   lastBeat=time.Time{}
   lastBeatSuccess=time.Time{}
   heartbeatFailures=0
   connectionLog("HR assignment confirmed; monitoring started")
   setText(statusText,"Assigned by HR. Waiting for first accepted heartbeat.")
   updateTrayTip("JellyGit Work Connect - Monitoring")
  }
 default:
 }
 if !assignmentPolling && now.Sub(lastAssignmentCheck) >= 30*time.Second {
		lastAssignmentCheck = now
		assignmentPolling = true
		go checkAssignmentAsync()
	}
	if !active {
        screenshotAllowed=false
        return
    }
	if now.Format("2006-01-02") != currentDate {
		currentDate = now.Format("2006-01-02")
		activeSecs = 0
		idleSecs = 0
		appSecs = map[string]int64{}
	}
	elapsed := now.Sub(lastTick)
	lastTick = now
	if active && elapsed > 0 && elapsed < 10*time.Second {
		seconds := int64(elapsed.Seconds())
		if seconds < 1 {
			seconds = 1
		}
		if idleDuration() >= 5*time.Minute {
			idleSecs += seconds
		} else {
			activeSecs += seconds
			name := foregroundApp()
			if len(name) > 60 {
				name = name[:60]
			}
			if _, ok := appSecs[name]; ok || len(appSecs) < 30 {
				appSecs[name] += seconds
			}
		}
	}
	select {
 case result:=<-heartbeatResults:
  heartbeatBusy=false
  if result!=nil {
   heartbeatFailures++
   // Never claim an attempted but failed heartbeat was accepted.
   diagnostic:="connection error"
   if strings.HasPrefix(result.Error(),"HRMS heartbeat returned HTTP ") {
    diagnostic=result.Error()
   }
   connectionLog("Heartbeat delivery failed: "+diagnostic+"; retry scheduled")
   setText(statusText,fmt.Sprintf("HRMS heartbeat failed: %s. Retrying (attempt %d).\r\nLast accepted: %s",diagnostic,heartbeatFailures,formatHeartbeatTime(lastBeatSuccess)))
   updateTrayTip("JellyGit Work Connect - Reconnecting")
  } else {
   if heartbeatFailures>0 {connectionLog("Heartbeat delivery recovered")}
   heartbeatFailures=0
   lastBeatSuccess=now
   setText(statusText,"Monitoring active. Last accepted heartbeat: "+formatHeartbeatTime(lastBeatSuccess))
   updateTrayTip("JellyGit Work Connect - Monitoring")
  }
 default:
 }
 interval:=30*time.Second
 if heartbeatFailures>0{interval=10*time.Second}
 if active && !heartbeatBusy && time.Since(lastBeat)>=interval {
  lastBeat=now
  heartbeatBusy=true
  snapshot:=payload{State:"monitoring",ActiveSeconds:activeSecs,IdleSeconds:idleSecs,Apps:copyAppSecs()}
  go func(p payload){
   err:=sendBeatPayload(p)
   select {case heartbeatResults<-err:default:}
  }(snapshot)
 }
 // Policy is server-controlled and never automatically enrolls screenshots.
 select {
 case policy:=<-screenshotPolicyResult:
  screenshotPolicyBusy=false
  screenshotHRApproved=policy.HREnabled
  screenshotAcknowledged=policy.Acknowledged
  screenshotAllowed=policy.Enabled && !cfg.ScreenshotsPaused
  configureScreenshotUI()
  if screenshotHRApproved && !screenshotAcknowledged {
   updateTrayTip("JellyGit Work Connect - screenshot notice requires review")
  }
 default:
 }
 if !screenshotPolicyBusy && now.Sub(lastScreenshotPolicyPoll)>=30*time.Second {
  screenshotPolicyBusy=true
  lastScreenshotPolicyPoll=now
  go readScreenshotPolicy()
 }
 select {
 case result:=<-screenshotConsentResult:
  screenshotConsentBusy=false
  if result.err==nil{
   screenshotAcknowledged=result.acknowledged
   screenshotAllowed=result.acknowledged && screenshotHRApproved && !cfg.ScreenshotsPaused
   configureScreenshotUI()
   if screenshotAllowed {
    connectionLog("Screenshot policy acknowledged")
    updateTrayTip("JellyGit Work Connect - screenshot capture enabled")
   }else{
    connectionLog("Screenshot consent withdrawn; capture paused")
    updateTrayTip("JellyGit Work Connect - screenshot capture paused")
   }
  } else {
   connectionLog("Screenshot consent request failed")
   if cfg.ScreenshotsPaused {
    screenshotAllowed=false
    setText(statusText,"Screenshots paused locally. Server acknowledgement will be retried.")
   }else{
    setText(statusText,"Screenshot acknowledgement failed. Retry from the status window.")
   }
  }
 default:
 }
 select {
 case err:=<-screenshotUploadResult:
  screenshotUploadBusy=false
  if err!=nil {connectionLog("Screenshot reporting unsuccessful; will retry later")}
  if err==nil {connectionLog("Screenshot upload confirmed")}
 default:
 }
 if screenshotAllowed && !cfg.ScreenshotsPaused && !screenshotUploadBusy && now.Sub(lastScreenshotAttempt)>=5*time.Minute &&
    idleDuration()<5*time.Minute && screenshotForegroundAllowed() {
  screenshotUploadBusy=true
  lastScreenshotAttempt=now
  go sendScreenshot()
 }
}
func stopWithReason() {
 if exitSending{return}
 reason:=strings.TrimSpace(getText(reasonEdit))
 if len([]rune(reason))<10{
  dialog("Please enter at least 10 characters to explain why you are closing the agent.")
  return
 }
 exitSending=true
 active=false
 screenshotAllowed=false
 // Work and UI remain separate: no HTTP request on the Win32 message thread.
 // Persist the exit explanation before attempting to contact HRMS.
 _=os.MkdirAll(dataDir(),0700)
 _=os.WriteFile(filepath.Join(dataDir(),"last-exit-reason.txt"),
  []byte(time.Now().Format(time.RFC3339)+"\n"+reason+"\n"),0600)
 setText(statusText,"Closing monitoring and notifying HRMS…")
 procEnableWindow.Call(confirmButton,0)
 go func(){
  err:=sendBeat("stopped",reason)
  select{case exitResult<-err:default:}
  procPostMessage.Call(hwnd,wmExitComplete,0,0)
 }()
}
func windowProc(h uintptr, message uint32, wp, lp uintptr) uintptr {
	switch message {
	case wmCreate:
		hwnd = h
		makeControl("STATIC", "JellyGit Work Connect  |  Activity status", 18, 16, 560, 24, 0, 0)
		statusText = makeControl("STATIC", "Initializing device connection...", 18, 50, 560, 65, 0, 0)
		exitButton = makeControl("BUTTON", "Exit Work Connect", 18, 125, 170, 40, btnExit, 0)
        screenshotInfo=makeControl("STATIC","Optional work-screen captures: HR requests an image every 5 minutes. Captures may contain sensitive data. Encrypted storage, 7-day retention. Agree only on an approved work device.",18,355,540,62,0,0)
        screenshotAgree=makeControl("BUTTON","Allow work screenshots",18,419,220,32,btnScreenConsent,0)
        screenshotDecline=makeControl("BUTTON","Not now",245,419,140,32,btnScreenDecline,0)
        configureScreenshotUI()
		reasonText = makeControl("STATIC", "Reason for exit (required, minimum 10 characters):", 18, 190, 540, 24, 0, 0)
		reasonEdit = makeControl("EDIT", "", 18, 221, 535, 58, 0, wsBorder|esMultiline)
		confirmButton = makeControl("BUTTON", "Confirm exit", 18, 300, 170, 38, btnConfirm, 0)
		cancelButton = makeControl("BUTTON", "Cancel", 200, 300, 170, 38, btnCancel, 0)
		configureExitUI(false)
        configureScreenshotUI()
		icon = notifyIcon{CbSize: uint32(unsafe.Sizeof(notifyIcon{})), Hwnd: hwnd, UID: 1, Flags: nifMessage | nifIcon | nifTip, CallbackMessage: wmTray}
		icon.HIcon, _, _ = procLoadIcon.Call(0, 32512) // standard application icon
		copy(icon.Tip[:], syscall.StringToUTF16("JellyGit Work Connect - Monitoring"))
		iconChange(true)
		// A missing or invalid enrollment cannot collect activity. Provide a clear
		// setup error instead of silently running an unconfigured background app.
		if err := loadConfig(); err != nil {
			dialog(err.Error())
			exiting = true
			procDestroyWindow.Call(hwnd)
			return 0
		}
		active = false // Never collect activity until HR assignment is confirmed.
		lastAssignmentCheck = time.Time{}
		setText(statusText, "Registering company laptop with HRMS. No activity collected before HR assignment.")
		updateTrayTip("JellyGit Work Connect - Pending assignment")
		procSetTimer.Call(hwnd, 1, 1000, 0)
        // Do not re-enter networking/status logic from WM_CREATE while the
        // parent window is still being constructed. WM_TIMER starts it shortly.
        // All network operations remain off the UI thread.
		return 0
	case wmTray:
		if lp == wmLButtonUp || lp == wmRButtonUp {
			showWindow()
		}
		return 0
	case wmCommand:
		switch int(wp & 0xffff) {
		case btnExit:
			configureExitUI(true)
		case btnCancel:
			configureExitUI(false)
		case btnConfirm:
            stopWithReason()
        case btnScreenConsent:
            if screenshotHRApproved && !screenshotConsentBusy {
                cfg.ScreenshotsPaused=false
                if err:=saveConfig();err!=nil {
                    dialog("Cannot save screenshot permission preference. "+err.Error())
                }else{
                    screenshotConsentBusy=true
                    setText(statusText,"Saving screenshot acknowledgement…")
                    go saveScreenshotConsent(true)
                }
            }
        case btnScreenDecline:
            cfg.ScreenshotsPaused=true
            screenshotAllowed=false
            if err:=saveConfig();err!=nil {
                dialog("Unable to save screenshot pause preference. "+err.Error())
            }
            configureScreenshotUI()
            setText(statusText,"Screenshot capture paused on this laptop.")
            if screenshotHRApproved && !screenshotConsentBusy {
                screenshotConsentBusy=true
                go saveScreenshotConsent(false)
            }
		}
		return 0
	case wmExitComplete:
        select {
        case err:=<-exitResult:
            if err!=nil{connectionLog("Exit notice delivery failed; reason saved locally")}
            if err==nil{connectionLog("Exit notice delivered")}
        default:
        }
        exiting=true
        procDestroyWindow.Call(hwnd)
        return 0
    case wmTimer:
        tick()
		return 0
	case wmClose:
		// X only hides the status window to the tray; monitoring stays active.
		// The explicit Exit action alone requires a reason.
		configureExitUI(false)
		procShowWindow.Call(hwnd, swHide)
		return 0
	case wmDestroy:
		if !exiting {
			active = false
		}
		iconChange(false)
		procKillTimer.Call(h, 1)
		procPostQuitMessage.Call(0)
		return 0
	}
	result, _, _ := procDefWindowProc.Call(h, uintptr(message), wp, lp)
	return result
}
func main() {
    // Win32 HWNDs, callbacks, message dispatch, and child controls are bound
    // to the OS thread that created them. Without this, Go may resume the
    // goroutine after a syscall on a different thread, leaving a visible but
    // non-responsive window (including the Exit form).
    runtime.LockOSThread()
    defer runtime.UnlockOSThread()
	// Prevent two double-clicked copies from enrolling the same workstation twice.
	mutexName, _ := syscall.UTF16PtrFromString("Local\\JellyGitActivityCompanion")
	mutex, _, mutexErr := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(mutexName)))
	if mutex == 0 {
		panic(mutexErr)
	}
	defer procCloseHandle.Call(mutex)
	if mutexErr == syscall.Errno(183) {
		return
	} // ERROR_ALREADY_EXISTS
	instance, _, _ := procGetModuleHandle.Call(0)
	callback := syscall.NewCallback(windowProc)
	cls := wndClass{CbSize: uint32(unsafe.Sizeof(wndClass{})), WndProc: callback, Instance: instance, Background: 6, ClassName: ptr("JellyGitActivityCompanionWindowV2")}
	atom, _, e := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&cls)))
	if atom == 0 {
		panic(e)
	}
	win, _, e := procCreateWindowEx.Call(0, cls.ClassName, ptr("JellyGit Work Connect v0.8.3"), wsOverlappedWindow, 300, 150, 590, 500, 0, 0, instance, 0)
	if win == 0 {
		panic(e)
	}
	var m msg
	for {
		v, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(v) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}