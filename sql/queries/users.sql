-- name: CreateUser :one
INSERT INTO users (id, created_at, updated_at, email, hashed_password)
VALUES (
    gen_random_uuid(),
    NOW(), NOW(),
    $1,
    $2
)
RETURNING *;

-- name: DeleteUsers :exec
Delete from users;

-- name: GetUserWithEmail :one
select * from users 
where email = $1;

-- name: UpdateUser :one
update users
set
    email = $2,
    hashed_password = $3
where id = $1
RETURNING *;

-- name: UpgradeWithId :exec
update users
set is_chirpy_red = true
where id=$1;