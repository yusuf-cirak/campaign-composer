# Senaryo modu

Label: wayfinder:map

## Destination

Test eden kişinin gerçek çalışan sistemde ekrandan arıza seçip "sistem söz verdiğini yapıyor mu?" sorusuna kanıtlı bir ✓ veya ✗ aldığı senaryo modunun onaylanmış tasarımı. Kararlar `DECISIONS.md`, ADR, `GLOSSARY.md` ve `docs/spec.md` dosyalarına, iş `docs/issues/` altında kodlanmaya hazır ticket'lara yazılır.

## Notes

- **Yalnızca karar üretilir.** Uygulama kodu yazılmaz. Araştırmanın deneme kodu `research/` branch'inde kalır; depoda uzak sunucu olmadığı için push edilmez.
- **Kullanıcının kesin seçimleri** (27 Aralık 2026):
  - Rastgele hata üreten bugünkü akış aynen kalır.
  - Senaryo kendi kampanyasını hazır örnekle açar; kampanya normal takip ekranından da izlenir.
  - Aynı anda tek koşu vardır. Bir koşuda birden çok arıza birleştirilebilir; her arızanın kendi başlangıcı ve süresi olur.
  - Arıza gerçektir: süreç gerçekten ölür, 30 sn, 1 dk veya 5 dk gibi seçilen süre sonunda geri gelir.
  - Worker'da kaç tanesinin ve hangi anda öleceği seçilir. O işi yapan worker ölür, rastgele biri değil.
  - Sözler koşudan önce yazar, sonunda her sözün yanında ✓ veya ✗ ile kanıtı görünür. Kanıt provider'ın gerçekten aldığı mesajlarla da karşılaştırılır.
  - Uzun iş beklemeleri (1, 5, 15 dakika; 1, 24, 72 saat) kısalır ve ekran gerçek süreyi de yazar. Çökme kurtarma ve kanal bekleme süreleri gerçek kalır.
  - Mod `docker compose up` ile açık gelir. Arayüzdeki seçim, Docker içinde container'ı öldüren komutu çalıştırır.
  - Koşular saklanır ve Grafana'da işaretlenir. Senaryo bir kez tanımlanır; ekran ve `make test-e2e` aynı tanımı kullanır. "Hepsini çalıştır" vardır.
  - Senaryonun bulduğu hata bu işe dahildir. Düzeltme bir kararı değiştiriyorsa önce kullanıcıya sorulur.
- **Tasarımın sınırları:**
  - Koşuyu yöneten parça `api`, `worker`, Postgres veya Valkey ölünce de çalışır.
  - Ekrandan gelen metin hiçbir zaman komuta eklenmez; yalnızca sabit listedeki adlar ve süreler kabul edilir. Container öldürebilen yetki bilgisayarda tam yetkiye dönüşebilir.
  - Uygulama kodunda "ölmüş gibi yap" dalı bulunmaz.
- **Çalışma biçimi:** Her soruda öneri yazılır, kullanıcının fikri somut senaryoyla çürütülmeye çalışılır.
- **Skill'ler:** Karar ticket'larında `grilling` ve `domain-modeling`; ayrıca `CLAUDE.md` içindeki ilgili tablo.
- **Eski mod:** `web/src/mocks/scenarios.ts`. Sahte API üzerinde görünümü dener, gerçek sistemi denemez.

## Decisions so far

- [Container'ı Docker içinden öldürüp geri açma](issues/01-container-oldurme.md): Docker yetkisi container adına veya etiketine göre süzülebilir; öldürülen container kendiliğinden kalkmaz, ona açılan yeni bağlantı reddedilmez, asılı kalır.
- [River'da işin sahibi ve çökme sonrası kurtarma](issues/02-river-cokme.md): işi yapan container Postgres'ten bulunur; yarım kalan iş çoğunlukla 60-95 saniyede sürer, ama iki dakika sözü her durumda tutmaz.
- [Senaryo listesi ve sözleri](issues/03-senaryo-listesi.md): yedi grupta arızalar ve yedi hazır birleşim; beş ortak söz ve her arızanın kendi sözü; sonuç ✓, ✗, "bilinen sınır" veya "denenmedi" olur.
- [Koşuyu yöneten parça ve yetkisi](issues/04-kosuyu-yoneten.md): ekrandan istek alan koşu yöneticisi ile soketi gören Docker kapısı ayrı servislerdir; geri açma süresini kapı sayar, ölen yönetici koşuyu kaldığı yerden sürdürür.
- [Worker'ın ölüm anını yakalama](issues/05-olum-ani.md): dört gönderim anı seçilir; worker, provider bekletmesi veya tek satır kilidiyle o anda tutulup öldürülür, isabet kanıtlanamazsa "denenmedi" olur.
- [Koşunun kaydı ve olay akışı](issues/06-kosu-kaydi.md): her koşu yöneticinin diskinde, olayları ve kanıtı içeren tek dosyadır; ekran bütün verisini yöneticiden, D52'nin akış biçimiyle alır; son 100 koşu saklanır.
- [Provider arızalarının birleştirilmesi](issues/07-provider-arizalari.md): yönetici süreli arızaları tek planda yollar, süreyi provider sayar ve sonunda kendiliğinden rastgele akışa döner; "ulaşılamama"da süreç açık kalır, bağlantıyı reddeder.
- [Uzun beklemelerin kısaltılması](issues/08-kisa-sureler.md): yalnızca provider'a ilk soru öne çekilir (20 saniye); sistem gerçek süreyi kendisi hesaplar, yönetici saati kendi kampanyasında değiştirir.
- [Sözlerin denetlenmesi ve kanıt](issues/09-sozlerin-denetimi.md): tanık provider'ın kaydıdır, kişi kişi karşılaştırılır; koşu her şey susunca, en geç son arızadan 8 dakika sonra biter; kanıtlanmış ihlal her zaman ✗, eksik kanıt "denenmedi" olur.
- [Senaryo ekranı](issues/10-senaryo-ekrani.md): kurulum, koşu ve sonuç tek zaman çizgisidir; servisler satır, arızalar bloktur, sözler ve olaylar altında durur; üst menüdeki "Senaryo modu" bağlantısından girilir.
- [Koşunun gözlemlenmesi](issues/11-gozlemlenebilirlik.md): yönetici arızaları iki mevcut Grafana sayfasına aralık olarak işaretler ve servislerin durumunu tek metrikle verir; ölen sürecin son saniyelerinin izi, logu ve metriği kaybolur, sözler bunlara dayanmaz.
- [AI arızalarının üretilmesi](issues/12-ai-arizalari.md): sahte AI koşu yöneticisinin içindedir ve gerçek istemciyle çağrılır; hiçbir koşu canlı modda da para harcamaz; AI koşusu mesaj göndermez, kampanya hazır olunca biter.
- [Otomatik testler](issues/13-testler.md): `make test-e2e` ekranla aynı yoldan üç koşu çalıştırır, hedef en çok 12 dakikadır; `make test` söz listesini dolaşır, bozma örneği olmayan sözde düşer.
- [Art arda gelen belirsiz yanıtta kanalın beklemesi](issues/16-belirsiz-yanitta-bekleme.md): kanal üçüncü belirsiz yanıtta durur; 500 kesintisi kimseyi `failed` yapmaz, kimseye iki mesaj göndermez.
- [Provider dönüşünde 90 saniye sözü](issues/20-provider-90-saniye.md): söz 100 saniye olur, uygulama değişmez.
- ["Hepsini çalıştır"ın kapsamı ve süresi](issues/17-hepsini-calistir.md): her arızayı en az bir kez deneyen 18 koşu, tahminen 50-55 dakika; ✗ çıkınca sıradakine geçer.
- [Kararları belgelere ve ticket'lara yazma](issues/14-spec-ve-ticketlar.md): kararlar D63-D67, ADR 0036 ve spec §14'te; iş 32-42 numaralı ticket'larda.
- [Eski worker'ın geç yazdığı sonuç](issues/15-gec-sonuc.md): olabiliyor; gönderim ve webhook kendini toparlar, AI üretimi başarısız olur ve ödenmiş yanıt atılır.
- [Geç gelen iş sonucunun AI üretimini bozması](issues/19-gec-sonuc-cozumu.md): AI üretimi dayanıklı yapılır; son çağrı 2,5 dakikadan yeniyse üretim yarıda kalmış sayılmaz.
- [Öldürülen servise asılı kalan bağlantılar](issues/18-asili-baglantilar.md): Postgres, Valkey ve `api` sözleri tutuyor; provider'ın 90 saniyesi uzun kesintide kanıtlanmadı.

## Not yet specified

Yok. Koşular yazılınca bulunan sistem hataları `docs/issues/` altında ayrı ticket olur ([41](../../issues/41-hepsini-calistir.md)).

## Out of scope

- Yalnızca görünümü deneyen eski senaryolar ("Uzun SMS", "Boş geçmiş" gibi). Sahte API'de kalırlar.
- Rastgele hata akışının değişmesi.
- Uygulama kodu. `docs/issues/` altındaki ticket'larla yazılır.
