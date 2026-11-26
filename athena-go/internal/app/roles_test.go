package app

import (
	"athena-go/internal/identity"
	"errors"
	"testing"
)

func TestSiteRolesAndMultipleBoardAssignments(t *testing.T) {
	ctx := t.Context()
	c, err := openStation(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	admin, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	if !admin.SystemAdmin || !admin.Staff {
		t.Fatal("初始系統管理員應保留既有站務職責")
	}
	manager := addTestMember(t, c, admin, "manager")
	moderator := addTestMember(t, c, admin, "moderator")
	member := addTestMember(t, c, admin, "reader")
	if manager.SystemAdmin || manager.Staff {
		t.Fatal("普通會員初始角色不符")
	}
	if err := c.SetStaff(ctx, admin, manager.Name, true); err != nil {
		t.Fatal(err)
	}
	manager, err = c.Authenticate(ctx, manager.Name, "synthetic member password")
	if err != nil || !manager.Staff || manager.SystemAdmin {
		t.Fatalf("站務角色：%+v, %v", manager, err)
	}
	public, err := c.CreateBoard(ctx, manager, "合成公開板", true)
	if err != nil {
		t.Fatal(err)
	}
	private, err := c.CreateBoard(ctx, manager, "合成會員板", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{public, private} {
		if err := c.AssignModerator(ctx, manager, id, moderator.Name); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := c.GuestReader().Boards(ctx); err != nil || len(got) != 1 || got[0].ID != public {
		t.Fatalf("訪客清單：%+v, %v", got, err)
	}
	if got, err := c.MemberReader(member).Boards(ctx); err != nil || len(got) != 2 {
		t.Fatalf("會員清單：%+v, %v", got, err)
	}
	var privatePost, publicPost int64
	for _, id := range []int64{public, private} {
		post, err := c.Post(ctx, member, id, 0, "合成文章", "合成內文")
		if err != nil {
			t.Fatal(err)
		}
		if id == private {
			privatePost = post
		} else {
			publicPost = post
		}
		if err := c.Moderate(ctx, moderator, post, true, "合成板務紀錄"); err != nil {
			t.Fatal(err)
		}
		if _, err := c.MemberReader(moderator).Article(ctx, post); err != nil {
			t.Fatal(err)
		}
		if err := c.Moderate(ctx, moderator, post, false, "恢復"); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.RemoveModerator(ctx, manager, private, moderator.Name); err != nil {
		t.Fatal(err)
	}
	if err := c.Moderate(ctx, moderator, privatePost, true, "板務操作"); !errors.Is(err, identity.ErrDenied) {
		t.Fatalf("未指派板主的角色限制：%v", err)
	}
	if err := c.Moderate(ctx, moderator, publicPost, true, "仍受指派看板"); err != nil {
		t.Fatal(err)
	}
	if err := c.Moderate(ctx, moderator, publicPost, false, "恢復"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetStaff(ctx, manager, member.Name, true); !errors.Is(err, identity.ErrDenied) {
		t.Fatalf("站務任免角色限制：%v", err)
	}
	if err := c.SetStaff(ctx, admin, manager.Name, false); err != nil {
		t.Fatal(err)
	}
	manager, err = c.Authenticate(ctx, manager.Name, "synthetic member password")
	if err != nil || manager.Staff || manager.SystemAdmin {
		t.Fatalf("任免後角色：%+v, %v", manager, err)
	}
}
