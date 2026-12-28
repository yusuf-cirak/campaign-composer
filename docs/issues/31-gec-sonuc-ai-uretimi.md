# 31: Geç gelen iş sonucu AI üretimini bitirmez

Status: done

**Kaynak:** D27; [ADR 0015](../adr/0015-ai-uretimi-river-valkey.md)

## Ne yapılacak

Postgres bağlantısını kaybeden worker'ın geç yazdığı sonuç, başka worker'da süren AI çağrısını "yarıda kaldı" diye bitirmez. Ödenmiş yanıt kullanılır.

## Önce bitmesi gerekenler

- [30](30-bekleme-ve-devre-kesici.md)

## Dikkat

- River geç sonucu yine yazabilir; yalnızca zararı kapanır.
- Çalıştırmanın başlangıcı Postgres saatiyle tutulur. Worker saatleri farklı olabilir.
- Durum nesnesine "geçen süre" konmaz: canlı akış durumları karşılaştırır ve her okumada değişen değeri değişiklik sanır.

## Kabul kriterleri

- [x] İzinli son çağrı sürerken gelen fazladan deneme üretimi bitirmez, çağrının yanıtı kullanılır, AI fazladan çağrılmaz
  - `TestCrash_LateErrorDoesNotEndARunningCall`
- [x] İşi kapanmış görünen, ama hâlâ yanıt verebilecek üretim sahipsiz sayılmaz; süresi geçince sayılır
  - `TestRevise_LocksEverythingElse`, `TestGeneration_LastRunIsLostOnlyWhenItCannotAnswer`
- [x] Hata, onu bulan denemenin kendisinde (gerçek bağlantı kopması) artık oluşmaz
  - `research/late-result` dalındaki deneme, beklenen sonuç "başarılı" yapılarak: 4/4 üretim senaryosu geçti
- [x] Değişmeyen kampanya canlı akışta yeniden yollanmaz
  - `TestTracking_ClientThatDoesNotReadIsDropped`
- [x] `make test`, `make test-e2e` ve `make lint` geçer
