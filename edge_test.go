package main

import (
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"os"
	"testing"
)

func TestInvalidIdentityAndDuplicate(t *testing.T) {
	s := fixture()
	s.Node.ResourceVersion = ""
	if Plan(s).Stage != "Invalid" {
		t.Fatal("version required")
	}
	s = fixture()
	s.Node.Spec.Unschedulable = true
	s.Pods[1].Name = s.Pods[0].Name
	if Plan(s).Stage != "Invalid" {
		t.Fatal("duplicate pod")
	}
}
func TestControllerReference(t *testing.T) {
	s := fixture()
	s.Node.Spec.Unschedulable = true
	s.Pods = s.Pods[:1]
	yes, no := true, false
	s.Pods[0].OwnerReferences = []meta.OwnerReference{{Kind: "ReplicaSet", Controller: &no}, {Kind: "DaemonSet", Controller: &yes}}
	if Plan(s).Stage != "Drained" {
		t.Fatal("controller is not always the first owner")
	}
	s.Pods[0].OwnerReferences = s.Pods[0].OwnerReferences[:1]
	if Plan(s).Stage != "Wait" {
		t.Fatal("no managing controller")
	}
}
func TestCommandRejectsIncompleteArrays(t *testing.T) {
	save := os.Args
	defer func() { os.Args = save }()
	for _, payload := range []string{"{", "{}", `{"node":{"metadata":{"name":"n","resourceVersion":"8"}},"pods":[]}`} {
		path := t.TempDir() + "/case.json"
		if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
			t.Fatal(err)
		}
		os.Args = []string{"planner", path}
		if execute() == nil {
			t.Fatal("partial snapshot")
		}
	}
}
func TestAmbiguousBackups(t *testing.T) {
	if _, err := Candidates([]Backup{{"a", "x", 1, false}, {"a", "x", 2, false}}, 1, 5); err == nil {
		t.Fatal("duplicate")
	}
}
