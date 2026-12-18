# The records of a topic with the preview of the selected record.
Source docs/screenshots/setup.tape

Type "/"
Type "dev.finance.payment"
Enter
Sleep 500ms
Enter
# keys are taken once all records are read
Wait+Screen@30s /Records:\s+500/
Wait+Screen@30s /Preview · Avro/
Down 2
Show
Sleep 500ms
Screenshot docs/screenshots/records-page.png
Sleep 100ms
