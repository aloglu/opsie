// Package ops provides an audited, policy-checked runner for privileged
// helper operations shared by the TUI and future interfaces such as MCP.
package ops

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/priv"
)

// ErrDenied is returned when an operation exceeds a Runner's Policy.
var ErrDenied = errors.New("operation not permitted by policy")

// Policy controls which classes of privileged operations a Runner may execute.
type Policy struct {
	AllowMutate      bool
	AllowDestructive bool
}

// AllowAll permits read, mutate, and destructive operations (used by the interactive TUI).
var AllowAll = Policy{AllowMutate: true, AllowDestructive: true}

// ReadOnly permits only read-only operations.
var ReadOnly = Policy{}

// Permits reports whether p allows access level a.
func (p Policy) Permits(a priv.Access) bool {
	switch a {
	case priv.AccessRead:
		return true
	case priv.AccessMutate:
		return p.AllowMutate
	case priv.AccessDestructive:
		return p.AllowDestructive
	}
	return false
}

// Grace is how much longer Run waits beyond priv.Timeout(op) so the helper's
// own timeout message is returned cleanly.
const Grace = 5 * time.Minute

// Runner executes privileged operations with policy checks and audit logging.
type Runner struct {
	Caller   priv.Caller
	AuditLog string
	Policy   Policy
}

// Run checks Policy, logs the request and outcome to AuditLog (if non-empty)
// for mutating/destructive operations, and invokes Caller.Call.
func (r Runner) Run(ctx context.Context, op string, args map[string]string, out any) error {
	access, ok := priv.OpAccess(op)
	if !ok {
		return fmt.Errorf("unknown operation %q", op)
	}
	if !r.Policy.Permits(access) {
		return fmt.Errorf("%w: %s requires %s access", ErrDenied, op, access)
	}
	if r.Caller == nil || !r.Caller.Alive() {
		return priv.ErrHelperGone
	}
	shouldAudit := r.AuditLog != "" && access != priv.AccessRead
	if shouldAudit {
		_ = audit.Log(r.AuditLog, audit.Entry{Action: op, Args: args, Result: "requested"})
	}
	runCtx, cancel := context.WithTimeout(ctx, priv.Timeout(op)+Grace)
	defer cancel()
	err := r.Caller.Call(runCtx, op, args, out)
	if shouldAudit {
		entry := audit.Entry{Action: op, Args: args, Result: "ok"}
		if err != nil {
			entry.Result, entry.Error = "failed", err.Error()
		}
		_ = audit.Log(r.AuditLog, entry)
	}
	return err
}
