# 41: Hepsini çalıştır ve geçmiş

Status: ready-for-agent

**Kaynak:** D63; spec §14 (Koşular); [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

Tek düğme 18 koşuyu sırayla çalıştırır ve tek sonuçta toplar.

## Önce bitmesi gerekenler

- [40](40-senaryo-ekrani.md)

## Dikkat

- Kendiliğinden tekrar yoktur; tekrar gerçek bir hatayı gizleyebilir.
- 18 koşunun her biri en az bir kez gerçekten çalıştırılır; ✗ çıkarsa bulunan hata ayrı ticket olur. Düzeltmesi bir kararı değiştiriyorsa önce kullanıcıya sorulur.

## Kabul kriterleri

- [ ] Hiçbir koşuda yer almayan arıza `make test`'i düşürür
- [ ] ✗ veya "denenmedi" çıkınca sıradakine geçilir; kısa koşular önce gelir
- [ ] Durdurmak süren koşuyu durdurur, kalanları iptal eder
- [ ] Ölen `runner` kaldığı koşudan sürdürür
- [ ] Başka kampanya sürüyorsa bekler ve nedenini yazar
- [ ] Başlamadan önce sayı ve tahmini süre, sürerken "5 / 18" ve kalan süre görünür
- [ ] Geçmişte tek satırdır: en kötü sonuç ve sayılar; açılınca koşular listelenir
- [ ] Docker yoksa süreç öldüren koşular "denenmedi" olur ve nedeni yazar
- [ ] 18 koşunun sonucu ve toplam süresi buraya yazılır; tahmin (50-55 dakika) spec ve D63'te ölçümle değiştirilir
