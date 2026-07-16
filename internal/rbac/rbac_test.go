package rbac

import "testing"

func TestPolicyRejectsUserManagementOperations(t *testing.T) {
	if (Policy{}).Allow(Request{Roles: []Role{RoleUser}, Permission: PermissionPauseTrading, ApprovalID: "A-1", SecondConfirmation: true}) {
		t.Fatal("user role must not pause trading")
	}
}

func TestPolicyRequiresApprovalForHighRiskOperations(t *testing.T) {
	policy := Policy{}
	if policy.Allow(Request{Roles: []Role{RoleAdmin}, Permission: PermissionFundAdjust}) {
		t.Fatal("fund adjust without approval must be rejected")
	}
	if !policy.Allow(Request{Roles: []Role{RoleAdmin}, Permission: PermissionFundAdjust, ApprovalID: "A-1", SecondConfirmation: true}) {
		t.Fatal("admin fund adjust with approval should be allowed")
	}
}

func TestPolicyAllowsOpsDiagnosticsAndReconcile(t *testing.T) {
	policy := Policy{}
	if !policy.Allow(Request{Roles: []Role{RoleOps}, Permission: PermissionDiagnostics}) {
		t.Fatal("ops diagnostics should be allowed")
	}
	if !policy.Allow(Request{Roles: []Role{RoleOps}, Permission: PermissionReconcile}) {
		t.Fatal("ops reconcile should be allowed")
	}
}
