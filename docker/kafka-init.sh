(kafka-topics --bootstrap-server broker:29092 --create --if-not-exists --topic dev.reporting.sale.json --replication-factor 1 --partitions 12 && echo "created dev.reporting.sale.json topic") &

(kafka-topics --bootstrap-server broker:29092 --create --if-not-exists --topic qa.reporting.sale.json --replication-factor 1 --partitions 12 && echo "created qa.reporting.sale.json topic") &

(kafka-topics --bootstrap-server broker:29092 --create --if-not-exists --topic dev.reporting.country.json --replication-factor 1 --partitions 12 && echo "created dev.reporting.country.json topic") &

(kafka-topics --bootstrap-server broker:29092 --create --if-not-exists --topic qa.reporting.country.json --replication-factor 1 --partitions 12 && echo "created qa.reporting.country.json topic") &

wait

# one producer per topic, a producer process for every record overloads the DNS of docker
for env in "dev" "qa"; do
  for i in {1..50}; do echo "{\"id\": $i}"; done | kafka-console-producer --bootstrap-server broker:29092 --topic $env.reporting.sale.json
  echo "Produced 50 messages to topic $env.reporting.sale.json"
done

# the groups are independent, each waits for its timeout
for env in "dev" "qa"; do
  for i in {1..2}; do
    kafka-console-consumer --bootstrap-server broker:29092 --topic $env.reporting.sale.json --group ktea-test-group-$i --from-beginning --timeout-ms 5000 &
  done
done
wait
