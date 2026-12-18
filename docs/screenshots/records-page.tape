# The records of a topic with the preview of the selected record.
Source docs/screenshots/setup.tape

Type "/"
Type "dev.finance.payment"
Enter
Sleep 500ms
Enter
# keys are taken once all records are read: the default limit of 500, at times
# one more is read (fixed by kfee 053ca2e, not ported yet)
Wait+Screen@30s /Records:\s+50[01]/
Wait+Screen@30s /Preview · Avro/
Down 2
Show
Sleep 500ms
Screenshot docs/screenshots/records-page.png
Sleep 100ms
