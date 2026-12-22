# tickets

The booking service of the [rankeddebugging](https://rankeddebugging.com)
flash-sale course. Buyers book seats over HTTP. The service records each
ticket in Postgres and charges the buyer through the bank.

This is your copy to change. The lab runs whatever image you point it at.

## How it's laid out

```
cmd/tickets/            main: reads the config and wires the parts together
internal/booking/       the domain: selling a seat and taking the payment
internal/store/postgres the booking.Store, in SQL
internal/bank/          the bank's API (Client), and the booking.Payments it provides
internal/httpapi/       HTTP: decode a request, call booking, map the answer
internal/config/        settings from the environment
internal/profiling/     the Go runtime's profiles, on their own port
chart/                  the Helm chart that runs the service: its Deployment and Service
install.sh              installs chart/ with helm; ./install.sh template renders it
```

The rules for selling a ticket live in `internal/booking`, and nowhere
else. It doesn't know about HTTP or SQL. It needs a `Store` and a
`Payments`, both interfaces, so its tests run on in-memory fakes. HTTP and
Postgres are adapters around it.

## The API

The campaign, a crowd of buyers, calls one endpoint:

```
POST /events/{id}/bookings   {"buyer": 42}
  201 {"ticket": 7}                booked and paid
  409 {"error": "sold_out"}        no seats left
  409 {"error": "limit_reached"}   the buyer has the most tickets allowed
  402 {"error": "declined"}        the bank refused the payment
  404 {"error": "not_on_sale"}
  500                              anything else
GET /healthz                       200 once the database answers
```

Keep these answers. The campaign scores the sale by them.

## The database

```sql
events   (id, name, capacity, price_cents, on_sale)
bookings (id, event_id, buyer, charge_id, booked_at)
```

To change it, add a file to `migrations/` with the next number, such as
`001_add_an_index.sql`. When the service starts, it applies the files it
hasn't applied yet, in order, and records each one in the
`schema_migrations` table. `000_schema.sql` is the schema the lab creates,
so it's already recorded.

- Each file runs in a transaction. If one fails, it changes nothing and the
  service stops instead of starting. Fix the file and deploy again.
- Some statements can't run in a transaction, such as `create index
  concurrently`. Put one in a file of its own with a line that starts
  `-- migrate: no transaction`.
- While a new version starts, the old one is still taking bookings, so a
  migration has to work for both.

You can try a change from the lab's console with `psql` first.

## The bank

A third party. Its state is its own, and it's slow and sometimes fails.
See the comment at the top of `internal/bank/client.go` for its API.

## Configuration

| Variable | What it is |
|---|---|
| `PGHOST`, `PGUSER`, `PGPASSWORD`, `PGDATABASE` | Postgres |
| `LISTEN_ADDR` | where the service listens, e.g. `:8080` |
| `PPROF_ADDR` | where the Go profiles are served for the lab's Profiles tab, e.g. `:6060` |
| `BANK_URL` | the bank's address |
| `BANK_TIMEOUT` | how long to wait for the bank per request |
| `BANK_ATTEMPTS` | how many times a charge is tried |
| `REQUEST_TIMEOUT` | how long a booking may take |
| `SHUTDOWN_TIMEOUT` | how long requests get to finish when the service stops |
| `TICKETS_PER_BUYER` | the most tickets one buyer may hold per event |
| `DB_MAX_CONNS` | the most database connections the service holds at once (unset: one per CPU) |

The lab sets all of them.

## Deploying to the lab

1. Make your own copy: **Use this template** on GitHub, or clone it and
   push it to a repo of yours. Keep it private: a public repo shows your
   solution to everyone.
2. Start a lab on the trial. Your lab builds your code itself, so you need
   no registry and no Docker of your own. Deploy from wherever you work
   (the lab's page, under **Connect**, shows how to set up each):
   - **your AI agent:** ask it to deploy; it edits the copy in your lab
     (`~/solution`) and deploys it
   - **your terminal:** from your copy, `rank-dbg lab deploy`. Or open
     the lab's shell with `rank-dbg lab shell`; the starter is in
     `~/solution`: `cd ~/solution && deploy --from .`
3. `deploy` waits until the new version answers `/healthz`. If it never
   does, the old version keeps serving and the new one's logs say why.
4. Each deploy saves your image and this chart, pointing at it, to your
   private space on rankeddebugging, and ends by printing the chart:
   `oci://…/charts/flashsale-tickets@sha256:…`. Only you and your
   evaluations can read it. Submit that one to be ranked.

The `image` workflow tests the service, checks the chart and builds the
image on every push, as a check: it pushes nothing.

## The chart

`chart/` says how the service runs: how many copies (`replicas` in
`chart/values.yaml`), with which image (`images.tickets`), and the
settings in the table above. Where Postgres and the bank are isn't in it.
The lab passes those in as `platform.*` values when it installs the chart.

```
./install.sh template    render it with platform.example.yaml, the values a lab gives
./install.sh             install it with $PLATFORM_VALUES, the lab's own
```

## Writing it in another language

The lab runs whatever image you give it, and the check tests what the
service does, not how it's written. A rewrite in Rust, Java or
anything else competes on the same leaderboard if it keeps these:

- **The API.** The answers above, and the pending answer the course's
  brief describes (`202`, then `GET /bookings/{id}`).
- **The settings.** It reads the variables in the table above. Only the
  profiles (`PPROF_ADDR`) are Go's own, so you can leave those out.
- **The data.** The check reads `events` and `bookings` directly, so keep
  those tables and what their columns mean. Add anything you like beside
  them.
- **Migrations, applied by the service itself** when it starts, so the lab
  never has to. Take the lock the lab takes while it creates the schema
  (`select pg_advisory_lock(hashtext('flashsale-tickets/migrations'))`).
  Record each file you apply in `schema_migrations (name, applied_at)`, and
  skip `000_schema`: the lab records it.
- **Its lifecycle.** It accepts connections only once it can serve, and
  `/healthz` says so. On SIGTERM it stops taking new requests and finishes
  the ones it has within `SHUTDOWN_TIMEOUT`: the check restarts it in the
  middle of a sale.
- **Its language, declared.** Set it in `chart/Chart.yaml`'s annotations,
  such as `dev.rankeddebugging.language: rust`, and the leaderboard shows it
  beside your solution. To link the badge to your code, add your repo's
  address there too, as `org.opencontainers.image.source`, once it's
  public.

## Building and testing

```
go build ./...
go test ./...
```
