// Command firebase-map reconciles legacy IDs without modifying any remote records.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	firebase "firebase.google.com/go/v4"
	"google.golang.org/api/option"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type pair struct{ UID, ID string }

func reconcile(ids []string, legacy map[string]string) ([]pair, error) {
	seen := map[string]bool{}
	var out []pair
	for _, id := range ids {
		uid := legacy[id]
		if uid == "" || seen[uid] || strings.HasPrefix(id, "fb:") || id == "" {
			return nil, errors.New("unmapped or ambiguous existing user; stop cutover")
		}
		seen[uid] = true
		out = append(out, pair{uid, id})
	}
	return out, nil
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	p, path := os.Getenv("FIREBASE_PROJECT_ID"), os.Getenv("FIREBASE_ID_MAP_FILE")
	if p == "" || path == "" || os.Getenv("DATABASE_URL") == "" {
		log.Fatal("missing project, map path or database URL")
	}
	var opts []option.ClientOption
	if sa := os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON"); sa != "" {
		opts = append(opts, option.WithCredentialsJSON([]byte(sa)))
	}
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: p}, opts...)
	if err != nil {
		log.Fatal("Firebase initialization failed")
	}
	auth, err := app.Auth(ctx)
	if err != nil {
		log.Fatal("Auth initialization failed")
	}
	fs, err := app.Firestore(ctx)
	if err != nil {
		log.Fatal("Firestore initialization failed")
	}
	defer fs.Close()
	db, err := gorm.Open(postgres.Open(os.Getenv("DATABASE_URL")), &gorm.Config{})
	if err != nil {
		log.Fatal("database unavailable")
	}
	var ids []string
	if db.WithContext(ctx).Raw("SELECT uid FROM user_models WHERE deleted_at IS NULL ORDER BY uid").Scan(&ids).Error != nil {
		log.Fatal("user query failed")
	}
	legacy := map[string]string{}
	for _, id := range ids {
		if id == "" || strings.Contains(id, "/") {
			log.Fatal("invalid local ID")
		}
		doc, err := fs.Collection("common_users").Doc(id).Get(ctx)
		if err != nil {
			log.Fatal("unresolved local ID; stop cutover")
		}
		uid, _ := doc.Data()["firebase_uid"].(string)
		legacy[id] = uid
	}
	users, err := reconcile(ids, legacy)
	if err != nil {
		log.Fatal(err)
	}
	unverified, disabled := 0, 0
	for _, item := range users {
		u, err := auth.GetUser(ctx, item.UID)
		if err != nil {
			log.Fatal("Firebase user lookup failed")
		}
		if !u.EmailVerified {
			unverified++
		}
		if u.Disabled {
			disabled++
		}
	}
	log.Printf("matched=%d unverified=%d disabled=%d", len(users), unverified, disabled)
	if len(users) == 0 {
		log.Fatal("empty database; verify environment")
	}
	if len(os.Args) == 1 {
		return
	}
	if len(os.Args) != 2 || os.Args[1] != "--write" {
		log.Fatal("expected --write")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		log.Fatal("cannot create new map")
	}
	err = json.NewEncoder(file).Encode(struct {
		Project string
		Users   []pair
	}{p, users})
	if file.Close() != nil || err != nil {
		log.Fatal("incomplete output; discard it")
	}
}
