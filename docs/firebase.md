# Firebase Authentication への切替手順

旧認証で使用していた Firebase プロジェクトを継続利用する。パスワード、プロバイダー連携、確認状態、無効化状態は Firebase に残る。既存のアプリ内 ID は変更しない。ログインはアプリごとに必要で、ログアウトもアプリ単位。メール未確認のユーザーには確認メールを送信し、確認後に再ログインしてもらう。

## 本番切替前

1. ステージング環境で先に検証する。Firebase Console でメールとパスワード、Google、承認済みドメイン（認証画面を配信する API のホスト）、メールテンプレート、利用量、料金プランを確認する。他のプロバイダーや MFA が必要なユーザーがいる場合は、対応するまで切替を保留する。
2. 旧認証の Firebase プロジェクト ID を確認し、対象アプリの PostgreSQL、Firebase Auth、Firestore のバックアップを保護する。アプリ独自の旧 Firebase プロジェクトとの取り違えに注意する。
3. Go モジュール直下で DATABASE_URL、FIREBASE_PROJECT_ID、FIREBASE_ID_MAP_FILE（リポジトリ外の新規パス）を設定する。移行専用の読み取り権限で ADC または FIREBASE_SERVICE_ACCOUNT_JSON を使う。秘密情報や対応表を Git・ログ・公開アーティファクトに保存しない。
4. `go run ./cmd/firebase-map` は読み取り専用。アプリの対象ユーザーごとに Firestore の common_users 文書 ID と firebase_uid、Firebase Auth の実在を照合する。欠落、重複、対象ゼロで停止する。旧 Firebase UID が残る場合は migration_records の application_id、source_user_id、common_firebase_uid と照合して解消する。メールだけで統合しない。
5. 旧アプリでの新規登録・更新を停止して件数を再確認し、`go run ./cmd/firebase-map --write` でアプリ固有の対応表を作る。ファイルは上書きできない。独立した保護ストレージにバックアップし、本番サーバーへ読み取り専用でマウントする。新規登録後はこの初回移行コマンドを再実行しない。

## 配置と検証

サーバーには FIREBASE_PROJECT_ID、FIREBASE_AUTH_DOMAIN、FIREBASE_WEB_API_KEY、FIREBASE_ID_MAP_FILE と Firebase Auth のユーザー読み取り用認証情報を設定する。実行時の Firestore アクセスは不要。既存のアプリセッション署名鍵を更新し、HTTPS と Secure Cookie を使用する。

旧ユーザーでログインし、プロフィール、所有データ、ログアウト、未確認・無効化済みユーザーの拒否、新規登録を確認する。認証時に Firebase の失効を確認するが、発行済みのアプリセッションは最長24時間残る。緊急停止時は署名鍵を更新する。新規ユーザー ID は fb: で始まる。切替直後は書き込みを制限し、不整合があれば旧バージョンと設定に戻す。新規書き込み後の復旧では差分を照合する。両アプリの検証完了まで旧基盤を削除しない。

[Firebase 料金](https://firebase.google.com/pricing) と [認証の上限](https://firebase.google.com/docs/auth/limits) を確認する。無料枠超過、電話認証、既存インフラの費用は別途確認が必要。
