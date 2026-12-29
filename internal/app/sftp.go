package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gdamore/tcell/v3"
	sftpb "github.com/paranoidi/paras-commander/internal/fsbackend/sftp"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/sshconfig"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// sftpPromptDismissSentinel is posted through the existing host-key/password open
// payloads so a cancelled wait can close its dialog on the UI goroutine.
const sftpPromptDismissSentinel = "\x00dismiss"

var errSFTPPromptCanceled = errors.New("sftp prompt canceled")

type sftpHostKeyWait struct {
	id     uint64
	prompt sftpb.HostKeyPrompt
	reply  chan sftpHostKeyReply
}

type sftpHostKeyReply struct {
	decision sftpb.HostKeyDecision
	err      error
}

type sftpPasswordWait struct {
	id     uint64
	prompt sftpb.PasswordPrompt
	reply  chan sftpPasswordReply
}

type sftpPasswordReply struct {
	password string
	err      error
}

type sftpConnectPayload struct {
	panelID int
	uri     string
	err     error
	gen     uint64
}

// sftpTouchConn is the default for sftpState.touchConn.
var sftpTouchConn = sftpb.TouchConn

func (s *sftpState) ensurePromptSem() chan struct{} {
	s.promptOnce.Do(func() {
		s.promptSem = make(chan struct{}, 1)
		s.promptSem <- struct{}{}
	})
	return s.promptSem
}

func (a *App) lockSFTPPrompt(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-a.sftp.ensurePromptSem():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *App) unlockSFTPPrompt() {
	a.sftp.ensurePromptSem() <- struct{}{}
}

func (a *App) nextSFTPPromptID() uint64 {
	return a.sftp.promptID.Add(1)
}

func sftpConnectPanelIndex(panelID int) (int, bool) {
	if !ui.IsBrowserPanel(panelID) {
		return 0, false
	}
	return panelID, true
}

func (a *App) nextSFTPConnectGen(panelID int) uint64 {
	idx, ok := sftpConnectPanelIndex(panelID)
	if !ok {
		idx = ui.PrimaryPanel
	}
	return a.panelInst(idx).connectGen.Add(1)
}

func (a *App) currentSFTPConnectGen(panelID int) uint64 {
	idx, ok := sftpConnectPanelIndex(panelID)
	if !ok {
		return 0
	}
	return a.panelInst(idx).connectGen.Load()
}

func (a *App) configureSFTP() error {
	cfg := a.config.SFTP
	sshConfigPath, err := sshconfig.ResolvePath(cfg.SSHConfigFile)
	if err != nil {
		return fmt.Errorf("resolve ssh config path: %w", err)
	}
	return sftpb.Configure(sftpb.Settings{
		KnownHostsFile: cfg.KnownHostsFile,
		SSHConfigFile:  sshConfigPath,
		IdleTimeout:    time.Duration(cfg.IdleTimeoutSecs) * time.Second,
		DialTimeout:    time.Duration(cfg.DialTimeoutSecs) * time.Second,
	}, sftpb.Prompts{
		HostKey:  a.promptSFTPHostKey,
		Password: a.promptSFTPPassword,
	})
}

func (a *App) openSFTPConnectDialog() {
	a.openSFTPConnectDialogForPanel(a.model.ActivePanel)
}

func (a *App) executeSFTPConnectURI(panelID int, raw string) {
	loc, err := pathloc.Parse(raw)
	if err != nil {
		a.setErrorMessage("SFTP", err)
		return
	}
	if loc.Scheme() != pathloc.SchemeSFTP {
		a.setErrorMessage("SFTP", fmt.Errorf("expected sftp:// URI, got %s", loc.Scheme()))
		return
	}
	if !ui.IsBrowserPanel(panelID) {
		panelID = a.model.ActivePanel
	}
	a.startSFTPConnect(panelID, loc)
}

func (a *App) startSFTPConnect(panelID int, loc pathloc.Path) {
	gen := a.nextSFTPConnectGen(panelID)
	a.setTransientMessage("Connecting to "+loc.Display(48)+"...", ui.MessageUrgencyInfo)
	touch := a.sftp.touchConn
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(a.config.SFTP.DialTimeoutSecs)*time.Second)
		defer cancel()
		err := touch(ctx, loc)
		_ = tcellshim.Wake(a.screen, sftpConnectPayload{
			panelID: panelID,
			uri:     loc.String(),
			err:     err,
			gen:     gen,
		})
	}()
}

func (a *App) applySFTPConnect(payload sftpConnectPayload) {
	if payload.gen != a.currentSFTPConnectGen(payload.panelID) {
		return
	}
	if payload.err != nil {
		a.setErrorMessage("SFTP connect", payload.err)
		a.render()
		return
	}
	if err := a.navigatePanelToDirectory(payload.panelID, payload.uri, ""); err != nil {
		a.setErrorMessage("SFTP browse", err)
	} else {
		a.setTransientMessage("Connected to "+payload.uri, ui.MessageUrgencyInfo)
	}
	a.render()
}

func (a *App) promptSFTPHostKey(ctx context.Context, p sftpb.HostKeyPrompt) (sftpb.HostKeyDecision, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := a.lockSFTPPrompt(ctx); err != nil {
		return sftpb.HostKeyReject, err
	}
	defer a.unlockSFTPPrompt()

	reply := make(chan sftpHostKeyReply, 1)
	id := a.nextSFTPPromptID()
	a.sftp.mu.Lock()
	if old := a.sftp.hostKeyWait; old != nil {
		a.sftp.hostKeyWait = nil
		old.reply <- sftpHostKeyReply{decision: sftpb.HostKeyReject, err: errSFTPPromptCanceled}
	}
	a.sftp.hostKeyWait = &sftpHostKeyWait{id: id, prompt: p, reply: reply}
	a.sftp.mu.Unlock()
	_ = tcellshim.Wake(a.screen, sftpHostKeyOpenPayload{prompt: p})
	select {
	case r := <-reply:
		return r.decision, r.err
	case <-ctx.Done():
		if a.takeHostKeyWait(id) != nil {
			_ = tcellshim.Wake(a.screen, sftpHostKeyOpenPayload{
				prompt: sftpb.HostKeyPrompt{Host: sftpPromptDismissSentinel},
			})
		}
		select {
		case r := <-reply:
			return r.decision, r.err
		default:
			return sftpb.HostKeyReject, ctx.Err()
		}
	}
}

func (a *App) promptSFTPPassword(ctx context.Context, p sftpb.PasswordPrompt) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := a.lockSFTPPrompt(ctx); err != nil {
		return "", err
	}
	defer a.unlockSFTPPrompt()

	reply := make(chan sftpPasswordReply, 1)
	id := a.nextSFTPPromptID()
	a.sftp.mu.Lock()
	if old := a.sftp.passwordWait; old != nil {
		a.sftp.passwordWait = nil
		old.reply <- sftpPasswordReply{err: errSFTPPromptCanceled}
	}
	a.sftp.passwordWait = &sftpPasswordWait{id: id, prompt: p, reply: reply}
	a.sftp.mu.Unlock()
	_ = tcellshim.Wake(a.screen, sftpPasswordOpenPayload{prompt: p})
	select {
	case r := <-reply:
		return r.password, r.err
	case <-ctx.Done():
		if a.takePasswordWait(id) != nil {
			_ = tcellshim.Wake(a.screen, sftpPasswordOpenPayload{
				prompt: sftpb.PasswordPrompt{Host: sftpPromptDismissSentinel},
			})
		}
		select {
		case r := <-reply:
			return r.password, r.err
		default:
			return "", ctx.Err()
		}
	}
}

type sftpHostKeyOpenPayload struct {
	prompt sftpb.HostKeyPrompt
}

type sftpPasswordOpenPayload struct {
	prompt sftpb.PasswordPrompt
}

func (a *App) openHostKeyDialog(p sftpb.HostKeyPrompt) {
	if p.Host == sftpPromptDismissSentinel {
		a.closeHostKeyDialog()
		return
	}
	a.model.HostKeyDialog = dialog.HostKeyDialogState{
		Open:        true,
		Host:        p.Host,
		KeyType:     p.KeyType,
		Fingerprint: p.Fingerprint,
		Focus:       dialog.HostKeyAccept,
	}
}

func (a *App) closeHostKeyDialog() {
	a.model.HostKeyDialog = dialog.HostKeyDialogState{}
}

func (a *App) takeHostKeyWait(id uint64) *sftpHostKeyWait {
	a.sftp.mu.Lock()
	defer a.sftp.mu.Unlock()
	wait := a.sftp.hostKeyWait
	if wait == nil || (id != 0 && wait.id != id) {
		return nil
	}
	a.sftp.hostKeyWait = nil
	return wait
}

func (a *App) takePasswordWait(id uint64) *sftpPasswordWait {
	a.sftp.mu.Lock()
	defer a.sftp.mu.Unlock()
	wait := a.sftp.passwordWait
	if wait == nil || (id != 0 && wait.id != id) {
		return nil
	}
	a.sftp.passwordWait = nil
	return wait
}

func (a *App) finishHostKeyDialog(decision sftpb.HostKeyDecision) {
	wait := a.takeHostKeyWait(0)
	a.closeHostKeyDialog()
	if wait != nil {
		wait.reply <- sftpHostKeyReply{decision: decision}
	}
}

func (a *App) openSFTPPasswordDialog(p sftpb.PasswordPrompt) {
	if p.Host == sftpPromptDismissSentinel {
		a.model.SFTPPasswordDialog = dialog.SFTPPasswordDialogState{}
		return
	}
	a.model.SFTPPasswordDialog = dialog.SFTPPasswordDialogState{Open: true, Login: p.User + "@" + p.Host}
}

// finishSFTPPassword closes the prompt and answers the waiting connection: with the typed
// password, or as canceled when ok is false.
func (a *App) finishSFTPPassword(ok bool) {
	ans := sftpPasswordReply{password: a.model.SFTPPasswordDialog.Password.Value}
	if !ok {
		ans = sftpPasswordReply{err: errSFTPPromptCanceled}
	}
	a.model.SFTPPasswordDialog = dialog.SFTPPasswordDialogState{}
	if wait := a.takePasswordWait(0); wait != nil {
		wait.reply <- ans
	}
}

// applySFTPPasswordEvent acts on a widget event of the password prompt (key or click): Enter in
// the input and OK answer with the password, Cancel cancels the login.
func (a *App) applySFTPPasswordEvent(e dlg.Event) {
	switch {
	case e.Kind == dlg.EventCaret:
		a.model.SFTPPasswordDialog.Password.SetCursor(e.Index)
	case e.ID != "":
		a.finishSFTPPassword(e.ID != dlg.Cancel)
	}
}

func (a *App) handleSFTPPasswordDialogKey(ev *tcell.EventKey) {
	d := &a.model.SFTPPasswordDialog
	if e, ok := dlg.HandleKey(dialog.SFTPPasswordView(*d), &d.Focus, ev); ok {
		a.applySFTPPasswordEvent(e)
		return
	}
	if d.FocusOnInput() {
		dialog.HandleFileDialogFieldKey(ev, &d.Password, a.keys.DialogInput, nil)
	}
}

// handleHostKeyDialogKey drives the host key prompt; Accept trusts the key for the session, Save
// also persists it, Reject (or Esc) refuses it.
func (a *App) handleHostKeyDialogKey(ev *tcell.EventKey) {
	d := &a.model.HostKeyDialog
	if !d.Open {
		return
	}
	if key, ok := dlg.HandleKey(dialog.HostKeyView(*d), &d.Focus, ev); ok {
		a.applyHostKeyEvent(key)
	}
}

// applyHostKeyEvent acts on a widget event of the host key prompt (key or click).
func (a *App) applyHostKeyEvent(key dlg.Event) {
	switch key.ID {
	case dialog.HostKeyAccept:
		a.finishHostKeyDialog(sftpb.HostKeyTrustSession)
	case dialog.HostKeySave:
		a.finishHostKeyDialog(sftpb.HostKeyTrustPersist)
	case dialog.HostKeyReject:
		a.finishHostKeyDialog(sftpb.HostKeyReject)
	}
}
