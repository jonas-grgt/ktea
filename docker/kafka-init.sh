kafka-topics --bootstrap-server broker:29092 --create --if-not-exists --topic dev.reporting.sale.json --replication-factor 1 --partitions 12
echo "created dev.reporting.sale.json topic"

kafka-topics --bootstrap-server broker:29092 --create --if-not-exists --topic qa.reporting.sale.json --replication-factor 1 --partitions 12
echo "created qa.reporting.sale.json topic"

kafka-topics --bootstrap-server broker:29092 --create --if-not-exists --topic dev.reporting.country.json --replication-factor 1 --partitions 12
echo "created dev.reporting.country.json topic"

kafka-topics --bootstrap-server broker:29092 --create --if-not-exists --topic qa.reporting.country.json --replication-factor 1 --partitions 12
echo "created qa.reporting.country.json topic"

for i in {1..50}; do
  for env in "dev" "qa"; do
    echo "{\"id\": $i}" | kafka-console-producer --bootstrap-server broker:29092 --topic $env.reporting.sale.json &
    echo "Produced message $i to topic $env.reporting.sale.json"
  done
done

for env in "dev" "qa"; do
  for i in {1..2}; do
    kafka-console-consumer --bootstrap-server broker:29092 --topic $env.reporting.sale.json --group ktea-test-group-$i --from-beginning --timeout-ms 5000
  done
done