# 33: Provider arıza planı

Status: ready-for-agent

**Kaynak:** D65; spec §14 (Provider planı), §9; [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

Mock provider süreli ve kimlikli arıza planı alır, isteği bekletebilir ve koşunun kampanyasında ne kabul ettiğini söyler.

## Önce bitmesi gerekenler

Yok, hemen başlanabilir.

## Dikkat

- Testlerin kullandığı `POST /admin/scenario` aynen kalır.
- Mock provider uygulamanın kodunu paylaşmaz (D59), `/admin` dışarı açılmaz.
- `runner` planı yolladıktan sonra ölebilir; süreyi provider sayar.

## Kabul kriterleri

- [ ] Süresi dolan arıza ve plan kendiliğinden biter, rastgele akış döner
- [ ] Aynı plan ikinci kez gelince hiçbir şey değişmez
- [ ] Aynı anda süren 429, 503 ve 500 istek istek sırayla döner
- [ ] Kabul edilmeden bekletilen istek, bağlantı koparsa veya süre dolarsa kaydedilmez; "bırak" denince kabul edilir
- [ ] "Ulaşılamama"da `/v1` bağlantısı reddedilir, webhook gitmez, `/admin` ve kayıtlar kalır; uygulama bunu "gitmedi" sayar
- [ ] "Çok geç işleme"de eski istek, aynı kişiler yeniden gelince veya arıza biterken kabul edilir
- [ ] Kişi arızaları sayıyla sınırlıdır, bir kişi tek arıza alır; telefon kapalı 100 kişinin 50'si ilk tekrarda açılır
- [ ] `GET /admin/campaign/{id}` yalnızca o kampanyayı verir; yanıtta telefon, email ve metin bulunmaz
- [ ] `GET /admin/plan` açılış kimliğini, arızaların başlangıç ve bitişini, bekleyen isteğin `batch_id`'sini verir
- [ ] Plan varken saniyede 100 sınırı açıktır
