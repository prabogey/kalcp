package main

import "errors"

var (
	errScope    = errors.New("Kalshi didn't confirm Read alone. Revoke the key if it has extra permissions, then register this public key with only Read selected")
	errRejected = errors.New("Kalshi rejected the key. Check the API Key ID for this public key, your production account and the computer clock, then retry")
	errBudget   = errors.New("Kalshi didn't confirm a read allowance. Check your account limits and retry")
	errOffline  = errors.New("Kalcp couldn't start or reach Kalshi. Check your connection and retry with the same key")
	errDesktop  = errors.New("Kalcp couldn't open setup. Use a graphical desktop and a current default browser on this computer, then retry")
	errClosed   = errors.New("Setup closed or timed out. Check status on this computer and reconnect to resume with the same public key")
)

// The presentation sees the public PEM and an attempt-bound pair of
// operations only. No profile, filenames, client output or MCP transport.
type connection struct {
	public string
	manual bool
	verify func(string) error
	cancel func() error
}

type action func(options, *result, string) error

func connect(o options, r *result, act action, show func(connection) error) error {
	o.desktop = true
	o.action = "status"
	if err := act(o, r, ""); err != nil {
		return err
	}
	if r.Mode == "signed" && !o.replace {
		o.action = "reuse"
		err := act(o, r, "")
		sanitizeDesktop(r)
		return err
	}
	prepared := result{Client: r.Client}
	o.action = "prepare-key"
	if err := act(o, &prepared, ""); err != nil {
		return err
	}
	r.Pending = true
	o.attempt = fingerprint(prepared.PublicKey)
	finish := func(name, id string) error {
		step := o
		step.action = name
		out := result{Host: r.Host, Client: r.Client}
		if err := act(step, &out, id); err != nil {
			return err
		}
		sanitizeDesktop(&out)
		*r = out
		return nil
	}
	return show(connection{public: prepared.PublicKey, manual: r.Client == "json",
		verify: func(id string) error { return finish("finish", id) },
		cancel: func() error { return finish("cancel", "") },
	})
}

// A JSON adapter still needs the agent to retrieve paths separately.
func sanitizeDesktop(r *result) {
	if r.Registration == "pending" {
		r.Servers = nil
		r.Next = "Server verified. Use --reuse --client json locally to finish client registration."
	}
}

// Allow only known, actionable messages through the browser boundary.
func feedback(err error) string {
	switch err {
	case errSecret:
		return "Paste the API Key ID from Kalshi. Use only letters, digits, hyphens and underscores (up to 128 characters)."
	case errRejected, errScope, errOffline, errBudget, errStorage, errInspect, errRegister, errPrivate, errBuild, errConflict, errExpired, errPending, errRollback:
		return err.Error() + "."
	default:
		return "Kalcp couldn't verify the connection. Close this tab and ask your assistant to check setup."
	}
}
