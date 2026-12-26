# ─────────────────────────────────────────────────────────────
# tamcp – local development configuration
#   Loaded with: tamcp --config ./config.hcl server
# ─────────────────────────────────────────────────────────────

debug = true

datadir = "./data"

logging {
  level = "debug"
  file  = ""   # empty → stderr (stdout is reserved for MCP)
}

server {
  name      = "tamcp"
  transport = "stdio"
}

database {
  driver = "sqlite"
  dsn    = "./data/tamcp.db"
}

# ── Analytic tools ───────────────────────────────────────────

tool "indicator" { enabled = true }

# Statistics, matrices, calculus, probability, machine learning and text.
tool "analysis" { enabled = true }

# train_model, predict, list_models and delete_model. Saved in the database.
tool "models" { enabled = true }

tool "sentiment" { enabled = true }

# Names of people, companies and places, tickers, amounts and dates in a text.
tool "ner" { enabled = true }

# Market data on disk: downloads, SQL, bars with indicators and screens. The
# news, tickers and other tables of the REST API use the apikey of provider
# "massive", the flat files use the keys of the s3 block.
tool "lake" {
  enabled         = true
  dir             = ""      # empty: the folder lake in datadir
  url             = ""      # a lake in a bucket, like gs://bucket/folder or s3://bucket/folder
  max_rows        = 200     # rows a tool returns
  timeout         = 60      # seconds a query can take
  memory_mb       = 4096    # memory a query can use
  allow_sync      = true    # let agents download
  max_sync_gb     = 50      # for the running downloads together
  allow_tick_data = false   # trades and quotes, gigabytes per day

  s3 {
    access_key = ""
    secret_key = ""
  }

  # Prices of today for the minute tables, with live_start or tamcp live.
  live {
    feeds   = ["stocks_minute", "crypto_minute", "forex_minute"]   # also stocks_second, indices_values
    flush   = 300                       # seconds between writes
    delayed = ["stocks", "indices"]     # markets that are 15 minutes behind in your plan
  }

  # Sign-in for url. Not needed after gcloud auth application-default login, or
  # with AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY.
  bucket {
    credentials_file = ""     # gs: a service account key
    access_key       = ""     # s3
    secret_key       = ""
    region           = ""
    endpoint         = ""     # other services with the S3 API, like MinIO or R2
    cache_mb         = 4096   # small files are kept on disk
    write            = false  # true: downloads and live prices go to the bucket
  }
}

# Charting (gonum/plot). Outputs PNGs to output_dir.
# auto_open pops the saved PNG in the OS default image viewer
# after each plot tool call. Set false on headless servers.
tool "plots" {
  enabled    = true
  output_dir = "./data/plots"
  width      = 800
  height     = 480
  dpi        = 96
  auto_open  = true
}

# ── Data providers ───────────────────────────────────────────

provider "csv" {
  enabled     = true
  prices_path = "./examples/prices.csv"
  orders_path = "./examples/orders.csv"
}

provider "massive" {
  enabled = false
  url     = "https://api.massive.com"

  rest {
    url    = "https://api.massive.com"
    apikey = ""
  }
}

provider "polymarket" {
  enabled = false
  url     = "https://gamma-api.polymarket.com"
  apikey  = ""
}

provider "kalshi" {
  enabled = false
  url     = "https://api.elections.kalshi.com/trade-api/v2"
  apikey  = ""
}

# ── Brokers (trading execution, placeholders) ────────────────

broker "polymarket" {
  enabled   = false
  url       = "https://gamma-api.polymarket.com"
  apikey    = ""
  apisecret = ""
}

broker "kalshi" {
  enabled  = false
  url      = "https://api.elections.kalshi.com/trade-api/v2"
  apikey   = ""
  email    = ""
  password = ""
}

broker "coinbase" {
  enabled   = false
  url       = "https://api.coinbase.com"
  apikey    = ""
  apisecret = ""
  sandbox   = false
}
