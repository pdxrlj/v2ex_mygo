package components

// ShowToast shows msg near the bottom of the window for a few seconds, as
// the outcome of what the user just did.
//
// The UI library queues toasts on the frame's context, which only exists
// while the view builds, so ShowToast records the message and Draw shows
// it on the next frame. That makes it safe to call while building, and
// from background work too.
func (v *View) ShowToast(msg string) {
	if msg == "" {
		return
	}
	v.toastMu.Lock()
	v.toastQueue = append(v.toastQueue, msg)
	v.toastMu.Unlock()
	v.invalidate()
}
