# gRPC FIX Gateway для брокеров

Шлюз отправляет брокеру события по одному двунаправленному gRPC-потоку
`fixgateway.realtime.v1.RealtimeService/Stream`. Это заявки, сделки, текущие торги и позиции
своей фирмы. Поток работает только на чтение: заявки подаются и снимаются через REST
(`/broker-swagger`).

## Подключение

| Параметр | Значение |
|---|---|
| Адрес | порт `8443`, только через VPN. Адрес и `ca.crt` выдаёт оператор |
| Шифрование | TLS 1.3. Сертификат сервера проверяется по `ca.crt` оператора; без TLS шлюз не работает |
| Авторизация | метаданные `authorization: Bearer <API-токен брокера>` |
| Доступ | статус и срок токена, статус брокера, IP-whitelist токена |

Токен передаётся только в метаданных, не в адресе. Проверку сертификата сервера не отключайте.

## Порядок работы

1. Открыть `Stream` с TLS и метаданными.
2. В течение 5 секунд отправить `subscribe` со списком событий. Пустой список — все события, разрешённые токену.
3. Получить `ready` с фактической подпиской, затем получать `event`.
4. Повторный `subscribe` полностью заменяет подписку. На `ping` шлюз отвечает `pong` с тем же `id`. Каждые 20 секунд шлюз сам присылает `pong` с пустым `id`.

Снимка при подключении нет, кроме позиций. Сначала загрузите текущее состояние через REST, затем применяйте события.

Первое сообщение:

```json
{"subscribe":{"event_types":["order.updated","trade.created","marketdata.tick","moneylimits.updated","depolimits.updated"]}}
```

Контракт (`realtime.proto`, выдаётся вместе с документом):

```proto
syntax = "proto3";
package fixgateway.realtime.v1;
import "google/protobuf/struct.proto";
import "google/protobuf/timestamp.proto";

service RealtimeService {
  rpc Stream(stream ClientMessage) returns (stream ServerMessage);
}

message ClientMessage { oneof command { Subscribe subscribe = 1; Ping ping = 2; } }
message Subscribe { repeated string event_types = 1; }
message Ping { string id = 1; }                       // не длиннее 128 символов

message ServerMessage { oneof response { Ready ready = 1; Event event = 2; Pong pong = 3; } }
message Ready { repeated string event_types = 1; }
message Pong { string id = 1; }
message Event {
  uint64 sequence = 1;                    // общий счётчик шлюза, пропуски номеров — норма
  string type = 2;
  google.protobuf.Struct data = 3;        // у брокерских событий пусто
  google.protobuf.Timestamp occurred_at = 4;
  string data_json = 5;                   // данные события в JSON
  bool removed = 6;                       // строка ушла из текущего набора
}
```

## События

| Событие | Право токена | `data_json` | REST |
|---|---|---|---|
| `order.updated` | `orders:read` | одна строка заявки QUIK `Orders` за сегодня; `removed=true` — строка ушла из таблицы | `GET /api/v1/orders`, `GET /api/v1/orders/{id}` |
| `trade.created` | `trades:read` | новая сделка QUIK `Trades` за сегодня | `GET /api/v1/trades` |
| `marketdata.tick` | `orders:read` или `marketdata:read` | изменённая строка текущих торгов; `removed=true` — инструмент ушёл из торгов | `GET /api/v1/market-data` |
| `moneylimits.updated` | `positions:read` | полный массив денежных позиций (`MoneyLimits`) | `GET /api/v1/positions/moneylimits` |
| `depolimits.updated` | `positions:read` | полный массив позиций по бумагам (`DepoLimits`) | `GET /api/v1/positions/depolimits` |

- Заявки, сделки и позиции приходят только по фирме токена. Текущие торги общие для всех.
- Строки передаются как в REST: имена колонок QUIK, точные числа, `null`. Читайте `data_json`, а не `data`.
- Позиции: сразу после `ready` приходит полный массив, затем новый полный массив при каждом изменении. Заменяйте прежний массив целиком, даже пустым. Утром до загрузки лимитов депозитарием массивы пусты — это нормально.
- У стакана (`GET /api/v1/orderbook`) событий нет, его читают через REST.

## Ограничения и ошибки

- Права и токен проверяются каждые 5 секунд. Отзыв токена или смена прав закрывают поток.
- Если у токена нет срока действия, одно подключение длится не больше 24 часов.
- Если клиент не принимает данные 5 секунд или отстаёт больше чем на 1024 события, шлюз отключает его.
- Пропущенные события не повторяются. После переподключения перечитайте состояние через REST и подпишитесь снова. Переподключайтесь с паузой, которая растёт после каждой неудачной попытки.

| Код gRPC | Причина |
|---|---|
| `UNAUTHENTICATED` | нет токена, токен неверный, истёк или отозван |
| `PERMISSION_DENIED` | неизвестное событие или у токена нет права на него |
| `INVALID_ARGUMENT` | первое сообщение не `subscribe`, слишком длинный `ping.id` |
| `DEADLINE_EXCEEDED` | `subscribe` не пришёл за 5 секунд; клиент не принимает данные |
| `RESOURCE_EXHAUSTED` | превышена частота запросов (пауза указана в `RetryInfo`) или клиент отстал |
| `UNAVAILABLE` | временный сбой на стороне шлюза, повторите позже |
