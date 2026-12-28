# 32: Docker kapısı

Status: ready-for-agent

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

- [ ] Yalnızca listedeki servis ve süre kabul edilir; başka ad, süre veya container kimliği reddedilir
- [ ] Başka Compose projesinin container'ına dokunulmaz
- [ ] Verilen `worker` adı kendi projesinde yoksa istek reddedilir, başkası öldürülmez
- [ ] Süresi dolan servis `runner` olmadan açılır; `gate` ölüp dönünce kapalı servisi açar
- [ ] Durum yanıtı ayakta olanı, sağlıklı olanı, son ölüm ve açılış saatini verir
- [ ] Testler gerçek Docker ve geçici container'larla `make test` içinde koşar
- [ ] Soket olmadan `docker compose up` çalışır, `gate` bunu bildirir
- [ ] Kapalı servis varken `docker compose down` elle denenir: container geri gelmez. Sonuç buraya yazılır
- [ ] `compose.yaml` içinde soketi bağlayan tek servis `gate`'tir, bir test bunu denetler
