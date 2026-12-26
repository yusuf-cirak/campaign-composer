# Spec'te ekranın ihtiyaç duyduğu eksikler

Type: grilling
Status: resolved

## Question

Ekranın ihtiyaç duyduğu ama spec'in tanımlamadığı şu konular nasıl çözülecek?

- **Test modunda talimat:** Mock LLM yalnızca örnek istekleri yanıtlar. Kitle, SMS ve email talimat kutuları test modunda ne yapar?
- **Kampanya adı:** `campaigns` tablosunda ad yok. Listede ne görünür?
- **Örnek istekler:** Ekran bunları nereden alır?
- **Toplam kişi:** Kanal sayıları kesişir. Kaç farklı kişiye ulaşıldığı gösterilecek mi?

## Answer

Kararlar D3, D37 ve D46'da, API ve tablo değişiklikleri `docs/spec.md` içindedir. Elenen seçenekler: [ADR 0020](../../../adr/0020-test-modu-ornekleri.md), [ADR 0021](../../../adr/0021-kampanya-adi-yoktur.md), [ADR 0022](../../../adr/0022-farkli-kisi-sayisi.md).

- **Test modunda talimat:** Her kartta 2 örnek talimat vardır, mock LLM yalnızca bunları yanıtlar. Örnek dışı istek veya talimat 422 `test_mode_example_only` alır ve hiçbir satır açılmaz. Yazılan metin kutuda kalır, altında açıklama ve örnekler görünür.
- **Kampanya adı:** Ad yoktur. Liste isteğin başını iki satırda gösterir; yanında tarih ve saat, kanallar ve durum yazar. Alıcıları hazırlanmış kampanyada kanal başına hedef de görünür.
- **Örnek istekler:** Tek kaynak Go kodudur, ekran `GET /api/meta` ile alır. İki modda da görünür. Tıklamak yalnızca kutuyu doldurur. Beklenen kişi sayısı yazılmaz, çünkü izin değişimi ve kapalı adresler sayıyı oynatır.
- **Farklı kişi:** Backend kanal sayılarıyla birlikte döner. Kitle kartında, başlatma penceresinde ve takip başlığında yazar: "3.000 SMS, 5.000 email, 6.200 farklı kişi". Takipteki sayı hazırlama bitince sabitlenir. SMS ve email ayrı izlenir; seçili kanalların hepsi tamamlanınca kampanya tamamlanır.
