# Chirpy

An Alternative to Twitter but more personal.

## Endpoints

### User

1. Create/Register User
`post` request to `api/users` with the request body of following json structure:

    ```json
    {
        "email": "<email>",
        "password": "<password>"
    }
    ```

2. User Login
Setting the current user to use the app.
`post` request to `api/login` with the request body of following json structure:

    ```json
    {
        "email": "<email>",
        "password": "<password>"
    }
    ```

3. Update User
Update user according to the given details.
`PUT` request to `api/users` with the request body of following json structure:

    ```json
    {
        "email": "<email>",
        "password": "<password>"
    }
    ```

and must contain jwt token in the Authorization header in format `Bearer <token>`

### Chirp

1. Create Chirp
`post` request to `api/chirps` with the request body of following json structure:

    ```json
    {
        "body": "<content of body>"
    }
    ```

2. Get Chirps  
`get` request to `/api/chirps` will retrieve all the chirps in database
    - optional query parameters (usage: ?parameter=value&--=--)
        1. author_id - any valid id of a chirp user that created the chirps
        2. sort - 'asc' / 'desc'
3. Get Chirp
`get` request to `/api/chirps/<chirp_id>` will retrieve a specific chirp
4. Delete Chirp
`delete` request to `/api/chirps/<chirp_id>` will delete the given chirp.

### Health

Check the health of server.
`get` request to `api/healthz`

--

Thanks for using and again if contributing.
