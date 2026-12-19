package main

import "testing"

func TestReconcile(t *testing.T) {
	ids := []string{"old1", "old2"}
	users, err := reconcile(ids, map[string]string{"old1": "uid1", "old2": "uid2"})
	if err != nil || len(users) != 2 || users[1] != (pair{"uid2", "old2"}) {
		t.Fatal(users, err)
	}
	for _, m := range []map[string]string{{"old1": "u"}, {"old1": "u", "old2": "u"}} {
		if _, err := reconcile(ids, m); err == nil {
			t.Error("unsafe mapping accepted")
		}
	}
}
