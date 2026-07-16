package rbac

type Role string

const (
	RoleUser            Role = "user"
	RoleRisk            Role = "risk"
	RoleOps             Role = "ops"
	RoleAdmin           Role = "admin"
	RoleInternalService Role = "internal_service"
)

type Permission string

const (
	PermissionPauseTrading  Permission = "pause_trading"
	PermissionResumeTrading Permission = "resume_trading"
	PermissionFundAdjust    Permission = "fund_adjust"
	PermissionReconcile     Permission = "reconcile"
	PermissionDiagnostics   Permission = "diagnostics"
)

type Request struct {
	Roles              []Role
	Permission         Permission
	ApprovalID         string
	SecondConfirmation bool
}

type Policy struct{}

func (Policy) Allow(req Request) bool {
	if highRisk(req.Permission) && (req.ApprovalID == "" || !req.SecondConfirmation) {
		return false
	}
	for _, role := range req.Roles {
		if roleAllows(role, req.Permission) {
			return true
		}
	}
	return false
}

func highRisk(permission Permission) bool {
	return permission == PermissionFundAdjust || permission == PermissionPauseTrading || permission == PermissionResumeTrading
}

func roleAllows(role Role, permission Permission) bool {
	switch role {
	case RoleAdmin:
		return true
	case RoleOps:
		return permission == PermissionPauseTrading || permission == PermissionResumeTrading || permission == PermissionDiagnostics || permission == PermissionReconcile
	case RoleRisk:
		return permission == PermissionReconcile || permission == PermissionDiagnostics
	case RoleInternalService:
		return permission == PermissionReconcile
	default:
		return false
	}
}
