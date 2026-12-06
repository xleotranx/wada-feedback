package service_test

import (
	"context"
	"errors"
	"testing"

	"wada-feedback/internal/service"
)

func TestCategoryNamesStayUnique(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")

	first, err := svc.CreateCategory(ctx, admin, "Billing")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateCategory(ctx, admin, "billing"); !errors.Is(err, service.ErrCategoryExists) {
		t.Fatalf("duplicate category name: %v, want ErrCategoryExists", err)
	}

	second, err := svc.CreateCategory(ctx, admin, "Invoices")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateCategory(ctx, admin, second.ID, "Billing", nil); !errors.Is(err, service.ErrCategoryExists) {
		t.Fatalf("rename onto an existing name: %v, want ErrCategoryExists", err)
	}
	// Renaming a category to its own current name (different case) is a no-op, not a collision.
	if _, err := svc.UpdateCategory(ctx, admin, first.ID, "BILLING", nil); err != nil {
		t.Fatalf("case-only rename of the same category: %v", err)
	}
}

func TestDeletedCategoryClearsPostTopic(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")

	cat, err := svc.CreateCategory(ctx, admin, "Billing")
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Invoice missing tax id", CategoryID: &cat.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteCategory(ctx, admin, cat.ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetPost(ctx, lan, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Category != nil {
		t.Fatalf("post kept deleted topic %+v", got.Category)
	}
	if _, err := svc.UpdateCategory(ctx, admin, cat.ID, "Gone", nil); !errors.Is(err, service.ErrCategoryNotFound) {
		t.Fatalf("update deleted category: %v, want ErrCategoryNotFound", err)
	}
}

// A new topic belongs after every existing position, even when an API client
// has moved a topic further down the list.
func TestNewCategoryAppendsAfterReorderedTopics(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")

	first, err := svc.CreateCategory(ctx, admin, "First")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateCategory(ctx, admin, "Second")
	if err != nil {
		t.Fatal(err)
	}
	far := int64(50)
	if _, err := svc.UpdateCategory(ctx, admin, second.ID, second.Name, &far); err != nil {
		t.Fatal(err)
	}
	third, err := svc.CreateCategory(ctx, admin, "Third")
	if err != nil {
		t.Fatal(err)
	}
	if third.Position <= far {
		t.Fatalf("new category position = %d, want after %d", third.Position, far)
	}
	cats, err := svc.ListCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, c := range cats {
		if c.ID >= first.ID {
			ids = append(ids, c.ID)
		}
	}
	want := []int64{first.ID, second.ID, third.ID}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("category order = %v, want %v", ids, want)
		}
	}
}
