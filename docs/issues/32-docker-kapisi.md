# 32: Docker kapısı

Status: done

**Kaynak:** D64; spec §14 (`gate`); [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

`gate` servisi listedeki bir servisi seçilen süre kadar öldürür ve geri açar. Docker soketini başka hiçbir servis görmez.

## Önce bitmesi gerekenler

Yok, hemen başlanabilir.

## Dikkat

- Öldürülen container kendiliğinden kalkmaz; geri açmak `gate`'in işidir, her açılışında da kapalı olanları açar.
- Soket root'a aittir, bu yüzden `gate` root çalışır. Dışarı port açmaz; yalnızca `runner` ile ortak ağdadır.
- Soket bağlanamasa da uygulamanın kalanı açılır. `SCC_DOCKER_SOCKET=/dev/null` süreç ölümlerini kapatır.

## Kabul kriterleri

- [x] Yalnızca listedeki servis ve süre kabul edilir; başka ad, süre veya container kimliği reddedilir
- [x] Başka Compose projesinin container'ına dokunulmaz
- [x] Verilen `worker` adı kendi projesinde yoksa istek reddedilir, başkası öldürülmez
- [x] Süresi dolan servis `runner` olmadan açılır; `gate` ölüp dönünce kapalı servisi açar
- [x] Durum yanıtı ayakta olanı, sağlıklı olanı, son ölüm ve açılış saatini verir
- [x] Testler gerçek Docker ve geçici container'larla `make test` içinde koşar
- [x] Soket olmadan `docker compose up` çalışır, `gate` bunu bildirir
- [x] Kapalı servis varken `docker compose down` elle denenir: container geri gelmez. 29 Aralık: `postgres` ve iki `worker` kapalıyken 18 saniyede kapandı, 40 saniye sonra hiçbir container yoktu
- [x] `compose.yaml` içinde soketi bağlayan tek servis `gate`'tir, bir test bunu denetler
