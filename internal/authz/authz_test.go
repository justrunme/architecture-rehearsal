package authz_test

import (
	"testing"

	"github.com/justrunme/architecture-rehearsal/internal/authn"
	"github.com/justrunme/architecture-rehearsal/internal/authz"
)

func principal(id, org string, roles ...string) authn.Principal {
	return authn.Principal{ID: id, Org: org, Roles: roles}
}

func TestRoleActionGrants(t *testing.T) {
	t.Setenv("REHEARSAL_CROSS_TENANT_ADMIN", "")
	a := authz.Default()
	orgRes := authz.Resource{Org: "acme"}

	viewer := principal("v", "acme", "viewer")
	if !a.Allow(viewer, authz.ActionRunRead, orgRes) {
		t.Fatal("viewer must read runs")
	}
	if a.Allow(viewer, authz.ActionRunWrite, orgRes) {
		t.Fatal("viewer must not write runs")
	}
	if a.Allow(viewer, authz.ActionRunCreate, orgRes) {
		t.Fatal("viewer must not create runs")
	}

	developer := principal("d", "acme", "developer")
	if !a.Allow(developer, authz.ActionRunCreate, orgRes) {
		t.Fatal("developer must create runs")
	}
	if a.Allow(developer, authz.ActionPolicyWrite, orgRes) {
		t.Fatal("developer must not write policy")
	}

	admin := principal("adm", "acme", "platform-admin")
	actions := []authz.Action{
		authz.ActionRunCreate, authz.ActionRunRead, authz.ActionRunWrite,
		authz.ActionEvidenceRead, authz.ActionClusterRead, authz.ActionClusterWrite,
		authz.ActionPolicyWrite, authz.ActionPolicyRead, authz.ActionJobRead,
		authz.ActionJobWrite, authz.ActionAuditRead, authz.ActionAdmin,
	}
	for _, act := range actions {
		if !a.Allow(admin, act, orgRes) {
			t.Fatalf("platform-admin must have %s", act)
		}
	}
}

func TestSameOrgAllowedCrossOrgDenied(t *testing.T) {
	t.Setenv("REHEARSAL_CROSS_TENANT_ADMIN", "")
	a := authz.Default()
	same := authz.Resource{Org: "acme"}
	other := authz.Resource{Org: "other"}

	roles := []string{"viewer", "developer", "operator", "platform-admin"}
	for _, role := range roles {
		p := principal(role, "acme", role)
		if !a.Allow(p, authz.ActionRunRead, same) {
			t.Fatalf("%s same-org access must be allowed", role)
		}
		if a.Allow(p, authz.ActionRunRead, other) {
			t.Fatalf("%s cross-org access must be denied by default", role)
		}
		if !a.CanAccessObject(p, authz.ActionRunRead, same) {
			t.Fatalf("%s CanAccessObject same-org must be allowed", role)
		}
		if a.CanAccessObject(p, authz.ActionRunRead, other) {
			t.Fatalf("%s CanAccessObject cross-org must be denied by default", role)
		}
	}
}

func TestEmptyPrincipalOrgDenied(t *testing.T) {
	t.Setenv("REHEARSAL_CROSS_TENANT_ADMIN", "")
	a := authz.Default()
	res := authz.Resource{Org: "acme"}
	unlabeled := authz.Resource{}

	for _, role := range []string{"viewer", "developer", "operator", "platform-admin"} {
		p := principal("unscoped", "", role)
		if a.Allow(p, authz.ActionRunRead, res) {
			t.Fatalf("%s with empty Principal.Org must be denied by Allow", role)
		}
		if a.CanAccessObject(p, authz.ActionRunRead, res) {
			t.Fatalf("%s with empty Principal.Org must be denied by CanAccessObject", role)
		}
		if a.Allow(p, authz.ActionRunRead, unlabeled) {
			t.Fatalf("%s with empty Principal.Org must be denied even if res.Org is empty", role)
		}
	}
}

func TestAllowPermitsEmptyResourceOrgForCreate(t *testing.T) {
	t.Setenv("REHEARSAL_CROSS_TENANT_ADMIN", "")
	a := authz.Default()
	developer := principal("d", "acme", "developer")
	if !a.Allow(developer, authz.ActionRunCreate, authz.Resource{}) {
		t.Fatal("Allow must permit empty res.Org on create paths")
	}
}

func TestCanAccessObjectDeniesUnlabeled(t *testing.T) {
	t.Setenv("REHEARSAL_CROSS_TENANT_ADMIN", "")
	a := authz.Default()
	unlabeled := authz.Resource{}

	for _, role := range []string{"viewer", "developer", "operator", "platform-admin"} {
		p := principal(role, "acme", role)
		action := authz.ActionRunRead
		if role == "operator" {
			action = authz.ActionRunWrite
		}
		if a.CanAccessObject(p, action, unlabeled) {
			t.Fatalf("%s must be denied unlabeled object access by default", role)
		}
	}
}

func TestCrossTenantAdminOverride(t *testing.T) {
	t.Setenv("REHEARSAL_CROSS_TENANT_ADMIN", "1")
	a := authz.Default()
	other := authz.Resource{Org: "other"}
	unlabeled := authz.Resource{}

	admin := principal("adm", "acme", "platform-admin")
	if !a.Allow(admin, authz.ActionRunRead, other) {
		t.Fatal("platform-admin must cross tenants when REHEARSAL_CROSS_TENANT_ADMIN=1")
	}
	if !a.CanAccessObject(admin, authz.ActionRunRead, other) {
		t.Fatal("platform-admin CanAccessObject must allow cross-tenant when override is on")
	}
	if !a.CanAccessObject(admin, authz.ActionRunRead, unlabeled) {
		t.Fatal("platform-admin CanAccessObject must allow unlabeled objects when override is on")
	}

	for _, role := range []string{"viewer", "developer", "operator"} {
		p := principal(role, "acme", role)
		if a.Allow(p, authz.ActionRunRead, other) {
			t.Fatalf("%s must still be denied cross-tenant access", role)
		}
		if a.CanAccessObject(p, authz.ActionRunRead, other) {
			t.Fatalf("%s CanAccessObject must still deny cross-tenant access", role)
		}
		if a.CanAccessObject(p, authz.ActionRunRead, unlabeled) {
			t.Fatalf("%s CanAccessObject must still deny unlabeled objects", role)
		}
	}
}
