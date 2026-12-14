# ToDo

- [x] Tags
- [x] Upvotes
- [x] More sorting options
- [ ] Better user profiles
- [x] Images (one per post)
- [x] Link posts

## Podman

Use rootless Podman with the `podman-compose` provider. Run these commands **only for a new forum**:

```sh
podman volume create --uid 5984 --gid 5984 noelo-data
openssl rand -hex 32 | tr -d '\n' | podman secret create noelo-password -
podman compose -f deploy/compose.yaml run --rm --build forum -init-db
```

Start the [forum](http://127.0.0.1:8080/) and [CouchDB](http://127.0.0.1:5984/_utils/) with `podman compose -f deploy/compose.yaml up -d`. Add `--build --force-recreate` after code changes. Both ports are local only. `down` keeps the volume and password.

## Simulations

We use HTTP simulations only. We don't write unit or integration tests, except for executable examples that show how to use the code. Only application assertions check the end state.

Run the simulations offline from `server/`:

```sh
go test -race -count=1 ./...
```
