-- Hanya kolom yang dipakai. Kolom lain (KTP, alamat, tanggal lahir, gaji, rekening) tidak dibaca API.
CREATE TABLE `pegawai` (
  `id` int(11) NOT NULL AUTO_INCREMENT,
  `nik` varchar(20) NOT NULL,
  `nama` varchar(50) NOT NULL,
  `jbtn` varchar(100) NOT NULL,
  `departemen` char(4) NOT NULL,
  `stts_aktif` enum('AKTIF','CUTI','KELUAR','TENAGA LUAR') NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `nik_2` (`nik`)
) ENGINE=InnoDB DEFAULT CHARSET=latin1;
