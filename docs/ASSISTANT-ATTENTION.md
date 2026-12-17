# What the assistant looks after, and how you steer it

Notes on how Hot Cross Buns keeps track of what it watches for you and how
you tell it what to raise. Added 17 December 2026.

## "What are you looking after for me?"

The assistant answers from one read of its own state: the inspection topic
`looking_after` of `hot_cross_buns_app_inspect`
(`cmd/hot-cross-buns/work_app_looking_after.go`). It combines every saved
schedule and reminder, this chat's watches and follow-up checks, and what is
waiting on you, and adds how to pause or stop each kind. The assistant lists
each item with that, so stopping something is one more message. Nothing is
read from accounts for this answer.

Test: `TestLookingAfterListsEverythingInOneRead`.
