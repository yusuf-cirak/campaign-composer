# 35: Sözlerin denetimi

Status: ready-for-agent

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

- [ ] Kimse kaybolmaz: hedef, son durumların toplamına ve provider'ın kaydına kişi kişi uyar
- [ ] Kimseye aynı kanaldan iki mesaj gitmez: gereksiz ikinci kabul, teslim edilmese de ✗ olur; "telefona ulaşılamadı" sonrası tekrar geçerlidir
- [ ] `api`'nin sayıları, `campaign_stats` ve `deliveries` aynıdır
- [ ] Son kontrolden önce kapanmış izne giden mesaj ✗ olur; sonra kapananların sayısı "ayırt edilemeyen" diye yazar
- [ ] Kampanya kendiliğinden tamamlanır; 8 dakikalık sınır dolunca eksik sözler ✗ olur, plan silinir, servisler açılır, kampanya iptal edilir
- [ ] Test, koddaki söz listesini dolaşır: her sözün sağlam kanıtı tek yerinden bozulur ve yalnızca o söz ✗ olur; bozma örneği olmayan söz testi düşürür
- [ ] Koşunun sonucu en kötü sözünkidir: ✗, "denenmedi", "bilinen sınır", ✓
- [ ] Arızasız gerçek koşu ✓ verir; süresi ölçülüp buraya yazılır
- [ ] Son izin kontrolü ve provider'a sorma adımı birer kez elle kaldırılır, gerçek koşunun ✗ verdiği buraya yazılır
