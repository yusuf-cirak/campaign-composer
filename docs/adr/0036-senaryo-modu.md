# Senaryo modu gerçek sistemi bozar, kanıtı provider'dan alır

Uygulamanın arızalara dayandığı, onu deneyen kişiye nasıl gösterilir?

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D63-D67. Her kararın ayrıntısı: [senaryo haritası](../wayfinder/senaryo/map.md).

## Koşuyu yönetenlerde elenen seçenekler

- **Tek servis:** Docker soketi bilgisayarda tam yetkidir. Tarayıcıdan istek alan koddaki bir açık bütün bilgisayarı verirdi.
- **Koşuyu `api`'nin yönetmesi:** `api` koşuda ölebilir.
- **`wollomatic/socket-proxy`:** Compose proje adına bağlıdır (`make test-e2e` başka ad kullanır) ve süre sayamaz.
- **Yedek yönetici ve lider seçimi:** Yönetici yeniden açılınca kaydı okuyup sürdürür; ikinci kopya kazanç getirmez.
- **Yalnızca `Origin` ile `Host`'u karşılaştırmak:** DNS rebinding saldırısında ikisi aynıdır. `Host` ayrıca sabit listede olmalıdır.

ADR 0013'teki "ek servis yok" kararıyla çelişmez: orada aynı iş ek servis olmadan yapılabiliyordu.

## Arızalarda elenen seçenekler

- **Uygulama koduna "ölmüş gibi yap" dalı koymak:** Gerçek çökmeyi denemez, üretim koduna test kodu girer (D62).
- **Rastgele bir `worker`'ı öldürmek:** İşi yapmayan süreç ölünce hiçbir şey denenmez, koşu yine de yeşil görünürdü.
- **Provider sürecini öldürmek:** Kayıtları bellektedir; kanıt da silinirdi. "Ulaşılamama"da süreç açık kalır, bağlantıyı reddeder.
- **Bugünkü tek kullanımlık yanıt listesi:** Süre bilmez; "30 saniye 503" anlatılamaz. Testler için kalır.
- **Provider arızalarına ayrı zaman dilimi vermek:** 503'ten sonra bekleyen kanal, sonraki dilimi hiç istek yollamadan geçirebilir. Üst üste gelenler istek istek sırayla döner.
- **Üretim koduna kısa süre ayarı koymak:** Diğer kampanyaları da etkilerdi. Yönetici yalnızca kendi kampanyasında ilk soru saatini öne çeker.
- **AI arızasında `llm.Mock`:** Gerçek istemciyi atlar. **Sahte AI'ı mock provider'a koymak:** o, uygulamanın kodunu paylaşamaz (D59).
- **Canlı modda koşuyu kapatmak:** Anahtar girmiş kişi modu hiç göremezdi.

## Denetimde elenen seçenekler

- **Yalnızca toplamları karşılaştırmak:** Birine iki mesaj gidip öbürüne hiç gitmemesi görünmezdi.
- **İzin değiştiriciyi kapatmak:** Yeni bir ayar yolu gerektirir ve sistemi gerçeğinden uzaklaştırır.
- **Sabit süre bekleyip bitirmek:** Kısa süre eksik kanıt, uzun süre boş bekleme üretir. Her şeyin susması beklenir.
- **Provider dönüşünde 90 saniye sözü:** Hesaplanan en kötü durum 88 saniyedir; sağlam sistemde ✗ verebilirdi. Bağlanma sınırını indirmek yavaş ama çalışan bağlantıyı kesebilir, en uzun beklemeyi 45 saniyeye indirmek provider'a daha sık yük bindirir. Söz 100 saniye oldu.
- **Yalnızca bozulan sözde örnek kimlik göstermek:** İlk biçim buydu. "Tutuldu, 299 kişi denetlendi" cümlesi kimin kaç mesaj aldığını söylemiyordu; "en fazla 3 mesaj" sözü 2 SMS ve 1 email sanıldı.
- **Sorunu olmayan kişileri de listelemek:** 8.000 kişinin listesi sorunlu olanı gizler ve dosyayı büyütür (grup başına 50 kişiyle bile 159 KB). Onların yalnızca sayısı yazılır.
- **Kendiliğinden yeniden denemek:** Tekrar, gerçek bir hatayı gizleyebilir.

## Kayıt, ekran ve gözlemde elenen seçenekler

- **Koşuyu Postgres veya Valkey'e yazmak:** İkisi de koşuda ölebilir.
- **Liste (A) ve rapor (C) ekranı:** Arızaların çakıştığı an listede görünmez; raporda genel akış zor okunur.
- **Grafana işaretini Loki'den okumak:** Aralık göstermez, her satır tek nokta olur.
- **Her izi anında yollamak:** Gönderimi yavaşlatır. Ölen sürecin son saniyelerinin izi kaybolur.
- **"Hepsini çalıştır"da her arızayı tek tek denemek:** Kabaca 75 dakika. Yalnızca ilk 7 hazır senaryo ise birçok arızayı denemezdi.

## Ölçümler

28 Aralık 2026, Docker Desktop.

| Deneme | Sonuç |
|---|---|
| Üç `worker` birlikte ölünce gönderimin sürmesi | En uzun 119,7 saniye; hesaplanan üst sınır yaklaşık 125 |
| Valkey yokken gönderimdeki en uzun ara, 7 kesinti | 3,2 saniye |
| `api` yokken, 5 kesinti | 1,1 saniye |
| Postgres dönünce, 8 kesinti | En uzun 6,3 saniye |
| Uzun provider kesintisi bitince ilk kabul | En uzun 73,2 saniye |
| 300 ve 900 saniyelik 500 kesintisi | `failed` yok, 68.000 kişinin hepsi tek mesaj aldı |
| Grafana'ya parolasız işaret ekleme, bitişini yazma, etiketle arama | Çalıştı; aynı istek iki kez gidince iki işaret oluştu |
| `postgres` ve iki `worker` kapalıyken `docker compose down` (29 Aralık) | 18 saniye sürdü, hiçbir container geri gelmedi |

**Denenmedi:** Aynı `worker`'da iki AI istemcisi, işaretlerin repodan yüklenen dashboard'da görünmesi, Mac ve Linux. Koşu süreleri tahmindir.
