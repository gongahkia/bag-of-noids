# Archived ACP adapter

Bag of Noids previously exposed a coding-oriented Agent Client Protocol adapter through
`bag-of-noids agent acp` and `bag-of-noids --mode acp`. Those entry points are retired. Bag of Noids'
product surface is the local browser conversation for persistent goals, knowledge,
and recurring work. Local automation can use the Work JSONL protocol through
`BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids work-rpc`
from a source checkout. See [Development](DEVELOPMENT.md).

The former adapter's implementation and tests remain in `internal/acp` as
historical regression material. It is not launched by the private application runtime, and its
Code-required `execute` mode is not a supported product path.
