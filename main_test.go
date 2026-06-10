package main

import (
	"strings"
	"testing"
)

func TestDatabaseCreateInsertSelect(t *testing.T) {
	db := newDatabase()

	steps := []string{
		"create table users (id, name);",
		"insert into users values (1, 'Alice');",
		"insert into users values (2, 'Bob');",
	}
	for _, step := range steps {
		if _, err := db.exec(step); err != nil {
			t.Fatalf("exec %q: %v", step, err)
		}
	}

	got, err := db.exec("select name, id from users;")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"name | id",
		"Alice | 1",
		"Bob | 2",
	}, "\n")
	if got != want {
		t.Fatalf("select result mismatch\nwant:\n%s\ngot:\n%s", want, got)
	}
}

func TestDatabaseRejectsWrongValueCount(t *testing.T) {
	db := newDatabase()
	if _, err := db.exec("create table users (id, name);"); err != nil {
		t.Fatal(err)
	}

	if _, err := db.exec("insert into users values (1);"); err == nil {
		t.Fatal("expected wrong value count to fail")
	}
}
