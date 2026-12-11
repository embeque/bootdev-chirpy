-- name: CreateRefreshToken :one
insert into refresh_tokens (token, created_at, updated_at, user_id, expires_at, revoked_at)
values (
    $1,
    NOW(), NOW(),
    $2, $3, null
)
returning *;

-- name: GetRefreshToken :one
select * from refresh_tokens
where token = $1;

-- -- name: GetUserFromRefreshToken :one
-- select users.* from users 
-- inner join refresh_tokens on refresh_tokens.user_id = users.id
-- where token = $1;

-- name: RevokeToken :one
update refresh_tokens
set 
    revoked_at = NOW(),
    updated_at = NOW()
where token = $1
returning *;

-- name: GetUserToken :one
select token from refresh_tokens
inner join users on users.id = refresh_tokens.user_id
where user_id = $1;