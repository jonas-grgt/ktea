# A short tour for the README: topics, records with preview, a record,
# the lag of a consumer group and a schema.
Output docs/screenshots/demo.gif
Source docs/screenshots/setup.tape

Show
Sleep 1.5s

# the records of a topic, the preview follows the selection
Type@80ms "/"
Sleep 300ms
Type@80ms "payment"
Sleep 600ms
Enter
Sleep 600ms
Enter
# keys are taken once all records are read: the default limit of 500, at times
# one more is read (fixed by kfee 053ca2e, not ported yet)
Wait+Screen@30s /Records:\s+50[01]/
Sleep 1s
Down@400ms 3
Sleep 1.5s

# the selected record with its headers
Enter
Sleep 2.5s
Escape
Sleep 800ms
Escape
Sleep 800ms

# the lag of a consumer group
Ctrl+L
Wait+Screen@20s /generator/
Sleep 800ms
Type@80ms "/"
Sleep 300ms
Type@80ms "generator"
Sleep 600ms
Enter
Sleep 500ms
Enter
Wait+Screen@20s /Total Lag/
Sleep 2.5s
Escape
Sleep 800ms

# a schema in the schema registry
Ctrl+L
Wait+Screen@20s /PaymentProcessed/
Sleep 800ms
Type@80ms "/"
Sleep 300ms
Type@80ms "PaymentProcessed"
Sleep 600ms
Enter
Sleep 500ms
Enter
Wait+Screen@20s /"namespace"/
Sleep 3s
