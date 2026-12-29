# 35: Sözlerin denetimi

Status: done

**Kaynak:** D63, D66; spec §14 (Denetim); [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

Koşu bitince kanıt toplanır ve beş ortak söz ✓, ✗, "denenmedi" veya "bilinen sınır" olarak yazılır.

## Önce bitmesi gerekenler

- [34](34-kosu-yoneticisi.md)

## Dikkat

- Hüküm saf bir fonksiyondur: kanıtı alır, sonuç döner.
- Boş veya eksik kanıt hiçbir zaman ✓ vermez.
- İzin değiştirici açık kalır; `customer_consents` yalnızca son değeri tutar, bu yüzden geçmişi `runner` saklar.

## Kabul kriterleri

- [x] Kimse kaybolmaz: hedef, son durumların toplamına ve provider'ın kaydına kişi kişi uyar
- [x] Kimseye aynı kanaldan iki mesaj gitmez: gereksiz ikinci kabul, teslim edilmese de ✗ olur; "telefona ulaşılamadı" sonrası tekrar geçerlidir
- [x] `api`'nin sayıları, `campaign_stats` ve `deliveries` aynıdır
- [x] Son kontrolden önce kapanmış izne giden mesaj ✗ olur; sonra kapananların sayısı "ayırt edilemeyen" diye yazar
- [x] Kampanya kendiliğinden tamamlanır; 8 dakikalık sınır dolunca eksik sözler ✗ olur, plan silinir, servisler açılır, kampanya iptal edilir
- [x] Test, koddaki söz listesini dolaşır: her sözün sağlam kanıtı tek yerinden bozulur ve yalnızca o söz ✗ olur; bozma örneği olmayan söz testi düşürür
- [x] Koşunun sonucu en kötü sözünkidir: ✗, "denenmedi", "bilinen sınır", ✓
- [x] Arızasız gerçek koşu ✓ verir; süresi ölçülüp buraya yazılır
- [x] Son izin kontrolü ve provider'a sorma adımı birer kez elle kaldırılır, gerçek koşunun ✗ verdiği buraya yazılır

## Ölçümler (29 Aralık 2026)

- **Arızasız koşu:** 57 ve 60 saniye (3.000 SMS, 5.000 email), beş söz de ✓. SMS yaklaşık 35, email 52 saniyede bitiyor.
- **Son izin kontrolü kaldırılınca:** Gerçek koşu izin sözünü ✗ verdi: 7.990 mesajda 22 ihlal, 1 ayırt edilemeyen. Diğer dört söz ✓ kaldı.
- **Provider'a sorma adımı kaldırılınca:** Yanıtsız kalan üç email batch'i yeniden gönderildi. Gerçek koşu "Kimseye iki mesaj gitmez" sözünü ✗ verdi: 8.263 mesajda 299 ikinci kabul. "Sorularak bulunur" ve bir kişiyle "Kimse kaybolmaz" da ✗ oldu.

İki deneme de reponun ayrı bir kopyasında yapıldı, koda girmedi.
