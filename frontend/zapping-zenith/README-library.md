# PDF library (Reading, Phase 1)

## 1. Database
Rename backend/migrations/reading_files.sql to your next number and run it.
Check one assumption first:  \d group_memberships
The code expects a `role` column holding owner / admin / moderator / member.
If yours differs, change the one query in internal/library/repository.go (MemberRole)
and canManage() in service.go.

## 2. Backend
    cd backend
    go get github.com/minio/minio-go/v7 github.com/google/uuid   # uuid is already approved
    go mod tidy
Copy over: internal/library/*, internal/config/config.go, cmd/main.go
(main.go also raises ReadTimeout to 120s so a 50 MB upload is not cut off.)

## 3. .env (never commit these; the application key is shown once by Backblaze)
    B2_ENDPOINT=s3.<region>.backblazeb2.com         # from the bucket page, "Endpoint"
    B2_KEY_ID=...
    B2_APP_KEY=...
    B2_BUCKET=your-bucket-name
    B2_PUBLIC_BASE_URL=https://f00X.backblazeb2.com/file/your-bucket-name
Without these the library page still loads and uploads answer 503 "file storage is not configured".
The bucket must be Public. The application key needs read + write + delete on that bucket.
No CORS rule is needed: PDFs are shown in an iframe and uploads/downloads go through the API.

## 4. Frontend (frontend/zapping-zenith/src)
Copy lib/api/endpoints.ts, lib/api/library.ts, styles/library.css and the two pages in pages/groups/[id]/reading/.
If you already have pages/groups/[id]/reading.astro, delete it (it would clash with the folder).
