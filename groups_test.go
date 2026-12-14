package wi

import (
	"context"
	"testing"
)

func TestGroupsListPathQueryAndTotal(t *testing.T) {
	m := newMock(t, reply{status: 200, body: `[{"jid":"1@g.us","name":"A","participants":12,"announce":false,"score":0.9,"custom":"x"}]`,
		header: map[string]string{"X-Total-Count": "41"}})
	g := m.client().Session(oddName).Groups

	res, err := g.List(context.Background(), ListGroupsOptions{Query: "ven", Fields: []string{"jid", "name"}, Participants: Bool(false), Limit: 5, Offset: 10})
	if err != nil {
		t.Fatal(err)
	}
	got := m.last(t)
	mustEq(t, "path", got.path, "/sessions/Vendas%20%E2%80%93%20SP%2F1%3Fx/groups")
	mustEq(t, "method", got.method, "GET")
	for k, v := range map[string]string{"query": "ven", "fields": "jid,name", "participants": "false", "limit": "5", "offset": "10"} {
		mustEq(t, "query "+k, got.query.Get(k), v)
	}
	if got.query.Has("session_id") {
		t.Error("list uses the path, not session_id")
	}
	if res.Total == nil || *res.Total != 41 {
		t.Fatalf("total = %v", res.Total)
	}
	gr := res.Groups[0]
	mustEq(t, "participants is a count", gr.Participants, 12)
	if gr.Announce == nil || *gr.Announce {
		t.Error("announce=false must be kept distinguishable from absent")
	}
	if string(gr.Extra["custom"]) != `"x"` {
		t.Errorf("extra field lost: %v", gr.Extra)
	}
	if _, known := gr.Extra["jid"]; known {
		t.Error("known field leaked into Extra")
	}
}

func TestGroupsListNoParamsNoTotalAndWrappedBody(t *testing.T) {
	m := newMock(t, ok(`{"groups":[{"jid":"1@g.us"},{"jid":"2@g.us"}]}`))
	res, err := m.client().Session("s").Groups.List(context.Background(), ListGroupsOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.last(t).query) != 0 {
		t.Errorf("query = %v", m.last(t).query)
	}
	if res.Total != nil {
		t.Errorf("total = %d, want nil without the header", *res.Total)
	}
	if len(res.Groups) != 2 {
		t.Errorf("groups = %d", len(res.Groups))
	}
}

func TestGroupsRoutes(t *testing.T) {
	ctx := context.Background()
	type call func(g *GroupsClient) error
	cases := []struct {
		name string
		path string
		call call
		want map[string]any
	}{
		{"create", "/groups/create", func(g *GroupsClient) error {
			_, err := g.Create(ctx, CreateGroupParams{Name: "N", Participants: []string{"1"}, Description: "d"})
			return err
		}, map[string]any{"name": "N", "participants": []any{"1"}, "description": "d"}},
		{"participants", "/groups/participants", func(g *GroupsClient) error {
			_, err := g.UpdateParticipants(ctx, UpdateParticipantsParams{GroupJID: "g", Participants: []string{"1"}, Action: ParticipantAdd})
			return err
		}, map[string]any{"groupJid": "g", "participants": []any{"1"}, "action": "add"}},
		{"promote", "/groups/participants", func(g *GroupsClient) error {
			_, err := g.PromoteParticipants(ctx, "g", []string{"1"})
			return err
		}, map[string]any{"groupJid": "g", "participants": []any{"1"}, "action": "promote"}},
		{"demote", "/groups/participants", func(g *GroupsClient) error {
			_, err := g.DemoteParticipants(ctx, "g", []string{"1"})
			return err
		}, map[string]any{"groupJid": "g", "participants": []any{"1"}, "action": "demote"}},
		{"remove", "/groups/participants", func(g *GroupsClient) error {
			_, err := g.RemoveParticipants(ctx, "g", []string{"1"})
			return err
		}, map[string]any{"groupJid": "g", "participants": []any{"1"}, "action": "remove"}},
		{"info", "/groups/info", func(g *GroupsClient) error { _, err := g.Info(ctx, "g"); return err }, map[string]any{"groupJid": "g"}},
		{"detailed", "/groups/participants/detailed", func(g *GroupsClient) error { _, err := g.ParticipantsDetailed(ctx, "g"); return err }, map[string]any{"groupJid": "g"}},
		{"invitelink", "/groups/invitelink", func(g *GroupsClient) error { _, err := g.InviteLink(ctx, "g"); return err }, map[string]any{"groupJid": "g"}},
		{"revoke", "/groups/invitelink/revoke", func(g *GroupsClient) error { _, err := g.RevokeInviteLink(ctx, "g"); return err }, map[string]any{"groupJid": "g"}},
		{"inviteinfo code", "/groups/inviteinfo", func(g *GroupsClient) error { _, err := g.InviteInfo(ctx, InviteCode("ABC")); return err }, map[string]any{"inviteCode": "ABC"}},
		{"inviteinfo link", "/groups/inviteinfo", func(g *GroupsClient) error {
			_, err := g.InviteInfo(ctx, InviteLink("https://chat.whatsapp.com/ABC"))
			return err
		}, map[string]any{"link": "https://chat.whatsapp.com/ABC"}},
		{"inviteinfo message", "/groups/inviteinfo", func(g *GroupsClient) error {
			_, err := g.InviteInfo(ctx, InviteMessage("g", "inv", "ABC", 1900000000))
			return err
		}, map[string]any{"groupJid": "g", "inviterJid": "inv", "inviteCode": "ABC", "expiration": float64(1900000000)}},
		{"join code", "/groups/join", func(g *GroupsClient) error { _, err := g.Join(ctx, InviteCode("ABC")); return err }, map[string]any{"inviteCode": "ABC"}},
		{"join link", "/groups/join", func(g *GroupsClient) error { _, err := g.Join(ctx, InviteLink("https://x/ABC")); return err }, map[string]any{"link": "https://x/ABC"}},
		{"leave", "/groups/leave", func(g *GroupsClient) error { _, err := g.Leave(ctx, "g"); return err }, map[string]any{"groupJid": "g"}},
		{"name", "/groups/name", func(g *GroupsClient) error { _, err := g.SetName(ctx, "g", "N"); return err }, map[string]any{"groupJid": "g", "name": "N"}},
		{"topic", "/groups/topic", func(g *GroupsClient) error { _, err := g.SetTopic(ctx, "g", "T"); return err }, map[string]any{"groupJid": "g", "topic": "T"}},
		{"photo", "/groups/photo", func(g *GroupsClient) error { _, err := g.SetPhoto(ctx, "g", "https://x/p.jpg"); return err }, map[string]any{"groupJid": "g", "image": "https://x/p.jpg"}},
		{"photo media", "/groups/photo", func(g *GroupsClient) error { _, err := g.SetPhotoMedia(ctx, "g", "med_1"); return err }, map[string]any{"groupJid": "g", "mediaId": "med_1"}},
		{"photo remove", "/groups/photo/remove", func(g *GroupsClient) error { _, err := g.RemovePhoto(ctx, "g"); return err }, map[string]any{"groupJid": "g"}},
		{"announce false", "/groups/announce", func(g *GroupsClient) error { _, err := g.SetAnnounce(ctx, "g", false); return err }, map[string]any{"groupJid": "g", "announce": false}},
		{"locked", "/groups/locked", func(g *GroupsClient) error { _, err := g.SetLocked(ctx, "g", true); return err }, map[string]any{"groupJid": "g", "locked": true}},
		{"ephemeral off", "/groups/ephemeral", func(g *GroupsClient) error { _, err := g.SetEphemeral(ctx, "g", EphemeralOff); return err }, map[string]any{"groupJid": "g", "expiration": float64(0)}},
		{"ephemeral 7d", "/groups/ephemeral", func(g *GroupsClient) error { _, err := g.SetEphemeral(ctx, "g", Ephemeral7Days); return err }, map[string]any{"groupJid": "g", "expiration": float64(604800)}},
		{"send-invite", "/groups/send-invite", func(g *GroupsClient) error {
			_, err := g.SendInvite(ctx, SendGroupInviteParams{GroupJID: "g", Numbers: []string{"1"}, Description: "d"})
			return err
		}, map[string]any{"groupJid": "g", "numbers": []any{"1"}, "description": "d"}},
		{"join-requests", "/groups/join-requests", func(g *GroupsClient) error { _, err := g.JoinRequests(ctx, "g"); return err }, map[string]any{"groupJid": "g"}},
		{"join-requests update", "/groups/join-requests/update", func(g *GroupsClient) error {
			_, err := g.UpdateJoinRequests(ctx, UpdateJoinRequestsParams{GroupJID: "g", JIDs: []string{"1"}, Action: JoinRequestApprove})
			return err
		}, map[string]any{"groupJid": "g", "jids": []any{"1"}, "action": "approve"}},
		{"join-approval", "/groups/settings/join-approval", func(g *GroupsClient) error { _, err := g.SetJoinApproval(ctx, "g", false); return err }, map[string]any{"groupJid": "g", "enabled": false}},
		{"member-add-mode", "/groups/settings/member-add-mode", func(g *GroupsClient) error {
			_, err := g.SetMemberAddMode(ctx, "g", MemberAddAdmins)
			return err
		}, map[string]any{"groupJid": "g", "mode": "admin_add"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newMock(t, ok(`{"success":true}`))
			if err := tc.call(m.client().Session(oddName).Groups); err != nil {
				t.Fatal(err)
			}
			got := m.last(t)
			mustEq(t, "method", got.method, "POST")
			mustEq(t, "path", got.path, tc.path)
			mustEq(t, "session_id", got.query.Get("session_id"), oddName)
			mustEq(t, "x-instance", got.header.Get("x-instance"), "")
			body := got.body(t)
			if len(body) != len(tc.want) {
				t.Errorf("body = %v, want %v", body, tc.want)
			}
			for k, want := range tc.want {
				if !equalJSON(body[k], want) {
					t.Errorf("body[%s] = %v, want %v", k, body[k], want)
				}
			}
		})
	}
}

func TestGroupsResults(t *testing.T) {
	ctx := context.Background()
	m := newMock(t,
		ok(`{"success":true,"group":{"jid":"g@g.us","name":"N","participants":3,"announce":true,"locked":false,"admins":["a"],"me":{"jid":"m","isAdmin":true,"isSuperAdmin":false},"participantList":[{"jid":"a","pn":"1@s.whatsapp.net","isAdmin":true,"isSuperAdmin":false}],"future":1}}`),
		ok(`{"success":false,"participants":[{"jid":"1","success":false,"status":403},{"jid":"2","pn":"2@s.whatsapp.net","success":true}]}`),
		ok(`{"groupJid":"g","participants":[{"jid":"a","role":"superadmin","phoneNumber":"1@s.whatsapp.net"}]}`),
		ok(`{"requests":[{"jid":"1@lid","requestedAt":"2026-12-01T00:00:00Z"}]}`),
		ok(`{"success":true}`),
		ok(`{"updated":[{"jid":"1","role":"participant"}]}`),
		ok(`{"sent":["1"],"failed":["2"]}`),
		ok(`{"success":true,"groupJid":"g@g.us"}`),
	)
	g := m.client().Session("s").Groups

	info, err := g.Info(ctx, "g")
	if err != nil {
		t.Fatal(err)
	}
	gi := info.Group
	if gi.Participants != 3 || !gi.Announce || gi.Me == nil || !gi.Me.IsAdmin || gi.ParticipantList[0].PN != "1@s.whatsapp.net" {
		t.Errorf("group = %+v", gi)
	}
	if string(gi.Extra["future"]) != "1" {
		t.Errorf("extra = %v", gi.Extra)
	}
	up, err := g.AddParticipants(ctx, "g", []string{"1", "2"})
	if err != nil {
		t.Fatal(err)
	}
	if up.Success || up.Participants[0].Status != 403 || !up.Participants[1].Success {
		t.Errorf("update = %+v", up)
	}
	det, _ := g.ParticipantsDetailed(ctx, "g")
	mustEq(t, "role", det.Participants[0].Role, RoleSuperAdmin)
	reqs, _ := g.JoinRequests(ctx, "g")
	mustEq(t, "requests", len(reqs), 1)
	_, _ = g.SetJoinApproval(ctx, "g", true)
	upd, _ := g.UpdateJoinRequests(ctx, UpdateJoinRequestsParams{GroupJID: "g", JIDs: []string{"1"}, Action: JoinRequestReject})
	mustEq(t, "updated", len(upd), 1)
	inv, _ := g.SendInvite(ctx, SendGroupInviteParams{GroupJID: "g", Numbers: []string{"1", "2"}})
	if len(inv.Sent) != 1 || len(inv.Failed) != 1 {
		t.Errorf("invite = %+v", inv)
	}
	j, _ := g.Join(ctx, InviteCode("A"))
	mustEq(t, "joined", j.GroupJID, "g@g.us")
}

func TestGroupsJoinRequestsEmptyIsNotNil(t *testing.T) {
	m := newMock(t, ok(`{}`))
	reqs, err := m.client().Session("s").Groups.JoinRequests(context.Background(), "g")
	if err != nil || reqs == nil || len(reqs) != 0 {
		t.Fatalf("reqs = %v, %v", reqs, err)
	}
}
